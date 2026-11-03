// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package steps

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

// TestChartsExternalPostgres requires an external database to replace the
// bundled PostgreSQL, its login certificates and its connection Secret.
func TestChartsExternalPostgres(t *testing.T) {
	root := repoRoot(t)
	values := manifestValues(t, root) + `
postgres:
  bundled: false
  existingSecret: database-logins
  serverCASecret: database-ca
  ownerRole: team_owner
  readWriteRole: team_runtime
`
	objects := helmTemplate(t, root, "agent-substrate", "team", values)
	for _, obj := range objects {
		if (obj.GetKind() == "StatefulSet" && obj.GetName() == "postgres") || obj.GetName() == "postgres-config" || obj.GetName() == "postgres-setup" || obj.GetName() == "ate-api-server-secret-envvars" {
			t.Errorf("external database renders %s", objectKey(obj))
		}
	}
	api := chartObject(t, objects, "Deployment", "ate-api-server")
	volumes, _, _ := unstructured.NestedSlice(api.Object, "spec", "template", "spec", "volumes")
	foundCA := false
	for _, v := range volumes {
		volume := v.(map[string]any)
		if volume["name"] == "postgres" {
			t.Error("external database projects bundled login certificates")
		}
		if volume["name"] == "postgres-server-ca" {
			foundCA = true
			checkChartField(t, volume, "database-ca", "secret", "secretName")
		}
	}
	if !foundCA {
		t.Error("external database has no server CA volume")
	}
	container := chartContainer(t, api, "containers", "ate-api-server")
	envFrom, _, _ := unstructured.NestedSlice(container, "envFrom")
	if !strings.Contains(string(mustYAML(t, envFrom)), "name: database-logins") {
		t.Error("API server does not read the external credentials Secret")
	}
	settings := chartObject(t, objects, "ConfigMap", "ate-api-server-envvars")
	checkChartField(t, settings.Object, "team_owner", "data", "ATE_API_POSTGRES_OWNER_ROLE")
	checkChartField(t, settings.Object, "team_runtime", "data", "ATE_API_POSTGRES_READ_WRITE_ROLE")
}

// TestChartsSharedSettings sets the values the charts share, and the ones a
// shared install changes, and requires each to reach every workload it
// applies to.
func TestChartsSharedSettings(t *testing.T) {
	root := repoRoot(t)
	values := manifestValues(t, root) + `
global:
  imageRegistry: mirror.example
  imagePullSecrets: [{name: global-pull}]
  imagePullPolicy: Always
images:
  tag: test
  pullSecrets: [{name: local-pull}, {name: global-pull}]
preview: ExternalVolumes
storage:
  backend: s3
  snapshotLocation: s3://snapshots/team
  transferServiceAccount: transfer@example.com
  env:
  - name: AWS_ACCESS_KEY_ID
    valueFrom:
      secretKeyRef: {name: storage-login, key: access-key}
auth:
  expectedJWTIssuer: https://cluster.example
  actorJWTIssuer: https://actors.example
apiServer:
  replicas: null
  resources: null
  authz:
    bootstrapOwners: user:operator@example.com
atelet:
  resources: null
  objectstorePlugin: {resources: null}
  imageCredentialProvider:
    enabled: true
    binDir: /opt/providers
    configFile: ""
    config: "apiVersion: kubelet.config.k8s.io/v1\nkind: CredentialProviderConfig\nproviders: []\n"
podcertController:
  postgresClientNamespace: team
  postgresClients: [team/client=reader]
serviceAccounts:
  ate-api-server:
    annotations: {identity.example/role: api}
`
	for _, chart := range []string{"agent-substrate", "agent-substrate-atelet", "agent-substrate-podcert"} {
		t.Run(chart, func(t *testing.T) {
			objects := helmTemplate(t, root, chart, "team", values)
			for _, obj := range objects {
				if obj.GetKind() != "Deployment" && obj.GetKind() != "DaemonSet" && obj.GetKind() != "StatefulSet" {
					continue
				}
				checkChartField(t, obj.Object, []any{map[string]any{"name": "local-pull"}, map[string]any{"name": "global-pull"}}, "spec", "template", "spec", "imagePullSecrets")
				for _, list := range []string{"containers", "initContainers"} {
					containers, _, _ := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", list)
					for _, c := range containers {
						container := c.(map[string]any)
						image := container["image"].(string)
						if !strings.HasPrefix(image, "mirror.example/") {
							t.Errorf("%s/%s image = %s", obj.GetName(), container["name"], image)
						}
						checkChartField(t, container, "Always", "imagePullPolicy")
					}
				}
				if obj.GetName() == "atelet" || obj.GetName() == "ate-api-server" {
					plugin := chartContainer(t, obj, "initContainers", "objectstore-plugin")
					if obj.GetName() == "atelet" {
						checkChartField(t, plugin, nil, "resources")
					}
					if !strings.Contains(string(mustYAML(t, plugin["env"])), "name: storage-login") {
						t.Errorf("%s plugin lacks storage credentials", obj.GetName())
					}
					main := chartContainer(t, obj, "containers", obj.GetName())
					checkChartField(t, main, nil, "resources")
					args, _, _ := unstructured.NestedStringSlice(main, "args")
					if !slices.Contains(args, "--preview=ExternalVolumes") {
						t.Errorf("%s lacks the shared preview gate", obj.GetName())
					}
				}
			}
			if chart == "agent-substrate" {
				api := chartObject(t, objects, "Deployment", "ate-api-server")
				checkChartField(t, api.Object, nil, "spec", "replicas")
				main := chartContainer(t, api, "containers", "ate-api-server")
				args, _, _ := unstructured.NestedStringSlice(main, "args")
				if !slices.Contains(args, "--authz-bootstrap-owners=user:operator@example.com") {
					t.Error("explicit API owner is missing")
				}
				settings := chartObject(t, objects, "ConfigMap", "ate-api-server-envvars")
				checkChartField(t, settings.Object, "https://actors.example", "data", "ATE_API_ACTOR_JWT_ISSUER")
				checkChartField(t, settings.Object, "s3://snapshots/team", "data", "ATE_API_SNAPSHOT_LOCATION")
				checkChartField(t, settings.Object, "transfer@example.com", "data", "ATE_API_SNAPSHOT_TRANSFER_SERVICE_ACCOUNT")
				sa := chartObject(t, objects, "ServiceAccount", "ate-api-server")
				checkChartField(t, sa.Object, "api", "metadata", "annotations", "identity.example/role")
				policy := chartObject(t, objects, "ConfigMap", "k8s-credential-provider-namespace-policy")
				checkChartField(t, policy.Object, "policies: []\n", "data", "namespace-policy.yaml")
			}
			if chart == "agent-substrate-atelet" {
				cm := chartObject(t, objects, "ConfigMap", "atelet-image-credential-provider")
				checkChartField(t, cm.Object, "apiVersion: kubelet.config.k8s.io/v1\nkind: CredentialProviderConfig\nproviders: []\n", "data", "config.yaml")
			}
			if chart == "agent-substrate-podcert" {
				main := chartContainer(t, chartObject(t, objects, "Deployment", "podcertificate-controller"), "containers", "controller")
				args, _, _ := unstructured.NestedStringSlice(main, "args")
				for _, want := range []string{"--postgres-client-namespace=team", "--postgres-client=team/client=reader", "--preview=ExternalVolumes"} {
					if !slices.Contains(args, want) {
						t.Errorf("podcert lacks %s", want)
					}
				}
			}
		})
	}
}

func chartObject(t *testing.T, objects []*unstructured.Unstructured, kind, name string) *unstructured.Unstructured {
	t.Helper()
	for _, obj := range objects {
		if obj.GetKind() == kind && obj.GetName() == name {
			return obj
		}
	}
	t.Fatalf("chart has no %s/%s", kind, name)
	return nil
}

func chartContainer(t *testing.T, obj *unstructured.Unstructured, list, name string) map[string]any {
	t.Helper()
	containers, _, _ := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", list)
	for _, c := range containers {
		container := c.(map[string]any)
		if container["name"] == name {
			return container
		}
	}
	t.Fatalf("%s has no %s/%s", objectKey(obj), list, name)
	return nil
}

func checkChartField(t *testing.T, object map[string]any, want any, fields ...string) {
	t.Helper()
	got, _, err := unstructured.NestedFieldNoCopy(object, fields...)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("%s (-want +got):\n%s", strings.Join(fields, "."), diff)
	}
}

func mustYAML(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := yaml.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
