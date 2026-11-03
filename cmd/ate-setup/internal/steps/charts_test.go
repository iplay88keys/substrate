// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package steps

import (
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"

	"go.ate.dev/substrate/cmd/ate-setup/internal/config"
	"go.ate.dev/substrate/cmd/ate-setup/internal/kube"
	"go.ate.dev/substrate/cmd/ate-setup/internal/kustomize"
	"go.ate.dev/substrate/internal/apiconfig"
	"go.ate.dev/substrate/internal/installdefaults"
	"go.ate.dev/substrate/pkg/postgressetup"
	"go.ate.dev/substrate/pkg/proto/ateconfigpb"
)

// The Helm charts under manifests/charts are copies of the install manifests.
// These tests render them and compare each object with the manifest it was
// copied from, after the changes ate-setup makes when it deploys them, so a
// manifest change the charts miss fails here. The charts' atenet-egress must
// equal atenet-egress.yaml, so TestEgressDNSLookupFamily covers its DNS
// settings too.

// TestChartsMatchManifests renders the four charts with values that reproduce
// the manifests and compares the objects.
func TestChartsMatchManifests(t *testing.T) {
	root := repoRoot(t)
	ns := installdefaults.SystemNamespace
	values := manifestValues(t, root)

	got := map[string]*unstructured.Unstructured{}
	for _, chart := range []struct{ name, namespace string }{
		{"agent-substrate-crds", "default"},
		{"agent-substrate-podcert", NamespacePodCert},
		{"agent-substrate-atelet", ns},
		{"agent-substrate", ns},
	} {
		for _, obj := range helmTemplate(t, root, chart.name, chart.namespace, values) {
			got[objectKey(obj)] = obj
		}
	}

	want := map[string]*unstructured.Unstructured{}
	for _, obj := range expectedObjects(t, root, ns) {
		want[objectKey(obj)] = obj
	}

	// Objects ate-setup creates through the API rather than from a manifest.
	compareSettings(t, got, ns)

	trimPostgresSetup(t, got["StatefulSet/ate-system/postgres"], want["StatefulSet/ate-system/postgres"])
	comparePolicyFile(t, got, want, "ConfigMap/ate-system/k8s-credential-provider-namespace-policy")

	for key, w := range want {
		g, ok := got[key]
		if !ok {
			t.Errorf("the charts render no %s", key)
			continue
		}
		if diff := cmp.Diff(normalize(w), normalize(g)); diff != "" {
			t.Errorf("%s differs from its manifest (-manifest +chart):\n%s", key, diff)
		}
		delete(got, key)
	}
	for key := range got {
		t.Errorf("the charts render %s, which no manifest has", key)
	}
}

// TestChartsMatchAgentgatewayComponents renders the agentgateway dataplane and
// compares it with the agentgateway Components over the envoy manifests.
func TestChartsMatchAgentgatewayComponents(t *testing.T) {
	root := repoRoot(t)
	values := manifestValues(t, root) + "atenet: {dataplane: agentgateway}\n"
	got := map[string]*unstructured.Unstructured{}
	for _, obj := range helmTemplate(t, root, "agent-substrate", installdefaults.SystemNamespace, values) {
		got[objectKey(obj)] = obj
	}

	install := filepath.Join(root, installDir)
	component := func(name string) string { return filepath.Join(install, "components", name) }
	e := &Env{Cfg: &config.Config{Router: config.RouterAgentgateway}}
	render := func(resource string, components ...string) map[string]*unstructured.Unstructured {
		raw, err := kustomize.Compose(filepath.Join(install, resource), append(components, component("agentgateway-static-mtls"))...)
		if err != nil {
			t.Fatal(err)
		}
		if raw, err = e.setAgentgatewayIngressAllowedSPIFFEIDs(raw); err != nil {
			t.Fatal(err)
		}
		if resource == "atenet-egress.yaml" {
			if raw, err = patchAgentgatewayEgressInject(raw, k8sProvider); err != nil {
				t.Fatal(err)
			}
		}
		objs, err := kube.DecodeManifestBytes(raw)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]*unstructured.Unstructured{}
		for _, obj := range objs {
			m[objectKey(obj)] = obj
		}
		return m
	}
	router := render("atenet-router.yaml", component("agentgateway"))
	egress := render("atenet-egress.yaml", component("agentgateway"), component("agentgateway-egress"))
	// The system overlay carries the router's Service and NetworkPolicy.
	system := render("agentgateway")

	for _, c := range []struct {
		key  string
		from map[string]*unstructured.Unstructured
	}{
		{"Deployment/ate-system/atenet-router", router},
		{"ConfigMap/ate-system/atenet-router-agentgateway-config", router},
		{"Service/ate-system/atenet-router", system},
		{"NetworkPolicy/ate-system/atenet-router", system},
		{"Deployment/ate-system/atenet-egress", egress},
		{"ConfigMap/ate-system/atenet-egress-agentgateway-substrate-config", egress},
	} {
		if got[c.key] == nil || c.from[c.key] == nil {
			t.Errorf("%s: chart has it %t, components have it %t", c.key, got[c.key] != nil, c.from[c.key] != nil)
			continue
		}
		if diff := cmp.Diff(normalize(c.from[c.key]), normalize(got[c.key])); diff != "" {
			t.Errorf("%s differs from the components (-components +chart):\n%s", c.key, diff)
		}
	}
	if got["ConfigMap/ate-system/atenet-router-envoy-config"] != nil {
		t.Error("the agentgateway dataplane renders the envoy router config")
	}
}

// TestChartsFollowReleaseNamespace renders every chart into another namespace
// and requires that none of them names the default namespaces.
func TestChartsFollowReleaseNamespace(t *testing.T) {
	root := repoRoot(t)
	values := manifestValues(t, root) + "podcertController: {postgresClientNamespace: substrate}\n"
	// The telemetry endpoint is an input, and ate-system-observability a
	// NetworkPolicy name.
	allowed := regexp.MustCompile(`ate-system-observability|` + regexp.QuoteMeta(valueOf(t, values, "telemetry", "otlpEndpoint")))
	for _, chart := range []string{"agent-substrate-podcert", "agent-substrate-atelet", "agent-substrate"} {
		for _, dataplane := range []string{"envoy", "agentgateway"} {
			raw := helmTemplateRaw(t, root, chart, "substrate", values+"atenet: {dataplane: "+dataplane+"}\n")
			for _, line := range strings.Split(raw, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "#") {
					continue
				}
				line = allowed.ReplaceAllString(line, "")
				if strings.Contains(line, "ate-system") || strings.Contains(line, NamespacePodCert) {
					t.Errorf("%s (%s) in namespace substrate: %s", chart, dataplane, strings.TrimSpace(line))
				}
			}
		}
	}
}

// TestValuesLargeMatchesSize10 requires values-large.yaml to carry the size10
// postgresql.conf ate-setup applies.
func TestValuesLargeMatchesSize10(t *testing.T) {
	root := repoRoot(t)
	var large struct {
		Postgres struct {
			Config string `json:"config"`
		} `json:"postgres"`
	}
	readYAML(t, filepath.Join(root, "manifests/charts/values-large.yaml"), &large)
	var patch struct {
		Data map[string]string `json:"data"`
	}
	readYAML(t, filepath.Join(root, installDir, "postgres-size10/postgres-config-patch.yaml"), &patch)
	if diff := cmp.Diff(patch.Data["postgresql.conf"], large.Postgres.Config); diff != "" {
		t.Errorf("values-large.yaml postgres.config differs from postgres-size10 (-size10 +values-large):\n%s", diff)
	}
}

// manifestValues returns chart values that reproduce the manifests: their
// storage backend, OTLP endpoint and image credential provider paths.
func manifestValues(t *testing.T, root string) string {
	t.Helper()
	values := map[string]any{
		"images":              map[string]any{"tag": "test"},
		"storage":             map[string]any{"backend": "gcs", "snapshotLocation": "gs://bucket/"},
		"auth":                map[string]any{"expectedJWTIssuer": inClusterIssuer},
		"credentialProviders": []any{map[string]any{"name": config.K8sCredentialProviderName}},
	}
	var otel struct {
		Data map[string]string `json:"data"`
	}
	readYAML(t, filepath.Join(root, installDir, "ate-otel-config.yaml"), &otel)
	telemetry := map[string]any{"otlpEndpoint": otel.Data["OTEL_EXPORTER_OTLP_ENDPOINT"]}
	env := map[string]any{}
	for k, v := range otel.Data {
		if k != "OTEL_EXPORTER_OTLP_ENDPOINT" {
			env[k] = v
		}
	}
	telemetry["env"] = env
	values["telemetry"] = telemetry

	provider := map[string]any{}
	atelet := map[string]any{}
	for _, obj := range decodeFile(t, filepath.Join(root, installDir, "atelet.yaml")) {
		if obj.GetKind() != "DaemonSet" {
			continue
		}
		// The chart sets ate.dev/sandboxClass itself; the rest, such as GKE's,
		// come from extraTolerations.
		tolerations, _, _ := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", "tolerations")
		atelet["extraTolerations"] = without(tolerations, "key", "ate.dev/sandboxClass")
		volumes, _, _ := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", "volumes")
		for _, v := range volumes {
			volume, _ := v.(map[string]any)
			hostPath, _, _ := unstructured.NestedString(volume, "hostPath", "path")
			switch volume["name"] {
			case "image-credential-provider-bin":
				provider["binDir"] = hostPath
			case "image-credential-provider-config":
				provider["configFile"] = hostPath
			}
		}
	}
	if len(provider) > 0 {
		provider["enabled"] = true
		atelet["imageCredentialProvider"] = provider
	}
	values["atelet"] = atelet

	raw, err := yaml.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// k8sProvider is the credential provider manifestValues selects.
var k8sProvider = []config.CredentialProvider{{Name: config.K8sCredentialProviderName, Address: config.K8sCredentialProviderAddress}}

// expectedObjects is the manifests the charts copy, changed the way ate-setup
// changes them when it deploys.
func expectedObjects(t *testing.T, root, ns string) []*unstructured.Unstructured {
	t.Helper()
	install := filepath.Join(root, installDir)
	read := func(name string) []byte {
		raw, err := os.ReadFile(filepath.Join(install, name))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	decode := func(raw []byte) []*unstructured.Unstructured {
		objs, err := kube.DecodeManifestBytes(raw)
		if err != nil {
			t.Fatal(err)
		}
		return objs
	}

	var objs []*unstructured.Unstructured
	for _, name := range []string{
		"ate-controller.yaml",
		"ate-otel-config.yaml",
		"ate-system-networkpolicies.yaml",
		"atelet.yaml",
		"atenet-router.yaml",
		"pod-certificate-controller.yaml",
		"postgres/postgres.yaml",
		"sandboxconfig-gvisor.yaml",
		"sandboxconfig-validation.yaml",
		"generated/role.yaml",
		"generated/ate.dev_csidriverconfigs.yaml",
		"generated/ate.dev_sandboxconfigs.yaml",
		"generated/ate.dev_workerpools.yaml",
		"../egress-credential-injection/k8s-credential-provider.yaml",
		"../egress-credential-injection/namespace-policy.yaml",
	} {
		objs = append(objs, decode(read(name))...)
	}

	idp, err := setIDPServerIssuer(read("ate-idp-server.yaml"), installdefaults.ActorJWTIssuer(ns))
	if err != nil {
		t.Fatal(err)
	}
	objs = append(objs, decode(idp)...)

	apiServer := decode(read("ate-api-server.yaml"))
	if err := setAPIServerAuthzArgs(apiServer, installdefaults.ClientPrincipal(ns)); err != nil {
		t.Fatal(err)
	}
	objs = append(objs, apiServer...)

	egress, err := (&Env{}).patchAtenetEgressInject(read("atenet-egress.yaml"), k8sProvider)
	if err != nil {
		t.Fatal(err)
	}
	objs = append(objs, decode(egress)...)

	var kept []*unstructured.Unstructured
	for _, obj := range objs {
		// The charts install no Namespace: Helm creates the release namespace.
		if obj.GetKind() == "Namespace" {
			continue
		}
		kept = append(kept, obj)
	}
	return kept
}

// compareSettings checks the settings objects ate-setup writes through the API
// against the builders it writes them with, and removes them from got.
// ate-api-server-envvars has no builder of its own, so only its presence is
// checked.
func compareSettings(t *testing.T, got map[string]*unstructured.Unstructured, ns string) {
	t.Helper()
	data := func(key, file string) string {
		obj := got[key]
		if obj == nil {
			t.Errorf("the charts render no %s", key)
			return ""
		}
		v, _, _ := unstructured.NestedString(obj.Object, "data", file)
		return v
	}

	wantSecret := buildAPIServerEnvVars(bundledPostgresDSN(postgressetup.ReadWriteUser), bundledPostgresDSN(postgressetup.OwnerUser), config.DefaultPostgresSchema)
	if obj := got["Secret/ate-system/ate-api-server-secret-envvars"]; obj == nil {
		t.Error("the charts render no Secret/ate-system/ate-api-server-secret-envvars")
	} else {
		gotSecret, _, _ := unstructured.NestedStringMap(obj.Object, "stringData")
		if diff := cmp.Diff(wantSecret, gotSecret); diff != "" {
			t.Errorf("ate-api-server-secret-envvars differs from ate-setup's (-ate-setup +chart):\n%s", diff)
		}
	}

	wantConfig, err := buildAPIConfig("info")
	if err != nil {
		t.Fatal(err)
	}
	var wantAPI, gotAPI ateconfigpb.APIConfig
	if err := prototext.Unmarshal([]byte(wantConfig), &wantAPI); err != nil {
		t.Fatal(err)
	}
	if err := prototext.Unmarshal([]byte(data("ConfigMap/ate-system/ate-api-config", "apiconfig.textproto")), &gotAPI); err != nil {
		t.Errorf("parsing the chart's apiconfig.textproto: %v", err)
	}
	if !proto.Equal(&wantAPI, &gotAPI) {
		t.Errorf("ate-api-config is %v, ate-setup writes %v", &gotAPI, &wantAPI)
	}

	gotAuthn, err := apiconfig.ParseAuthenticationConfig([]byte(data("ConfigMap/ate-system/ate-api-authentication", "authentication.yaml")))
	if err != nil {
		t.Errorf("parsing the chart's authentication.yaml: %v", err)
	} else {
		want := &apiconfig.AuthenticationConfig{JWTProviders: []apiconfig.JWTProviderConfig{kubernetesJWTProvider(inClusterIssuer)}}
		if diff := cmp.Diff(want, gotAuthn); diff != "" {
			t.Errorf("ate-api-authentication differs from ate-setup's (-ate-setup +chart):\n%s", diff)
		}
	}

	for _, key := range []string{
		"ConfigMap/ate-system/ate-api-config",
		"ConfigMap/ate-system/ate-api-authentication",
		"ConfigMap/ate-system/ate-api-server-envvars",
		"ConfigMap/ate-system/postgres-setup",
		"Secret/ate-system/ate-api-server-secret-envvars",
	} {
		if got[key] == nil {
			t.Errorf("the charts render no %s", key)
		}
		delete(got, key)
	}
}

// trimPostgresSetup checks the chart's additions to the bundled PostgreSQL:
// postStart runs setup.sql after the manifest's own script, from the
// postgres-setup ConfigMap. It removes them so the rest compares as is.
func trimPostgresSetup(t *testing.T, got, want *unstructured.Unstructured) {
	t.Helper()
	if got == nil || want == nil {
		t.Fatal("no StatefulSet/postgres in the charts or the manifests")
	}
	script := func(obj *unstructured.Unstructured) string {
		containers, _, _ := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", "containers")
		container, _ := containers[0].(map[string]any)
		command, _, _ := unstructured.NestedStringSlice(container, "lifecycle", "postStart", "exec", "command")
		return command[len(command)-1]
	}
	wantScript, gotScript := script(want), script(got)
	if !strings.HasPrefix(gotScript, wantScript) || !strings.Contains(gotScript, "-f /etc/postgres-setup/setup.sql") {
		t.Errorf("postgres postStart does not extend the manifest's script with setup.sql:\n%s", gotScript)
	}
	containers, _, _ := unstructured.NestedSlice(got.Object, "spec", "template", "spec", "containers")
	container, _ := containers[0].(map[string]any)
	if err := unstructured.SetNestedStringSlice(container, []string{"/bin/sh", "-ec", wantScript}, "lifecycle", "postStart", "exec", "command"); err != nil {
		t.Fatal(err)
	}
	mounts, _, _ := unstructured.NestedSlice(container, "volumeMounts")
	container["volumeMounts"] = without(mounts, "name", "setup")
	containers[0] = container
	volumes, _, _ := unstructured.NestedSlice(got.Object, "spec", "template", "spec", "volumes")
	if err := unstructured.SetNestedSlice(got.Object, containers, "spec", "template", "spec", "containers"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedSlice(got.Object, without(volumes, "name", "setup"), "spec", "template", "spec", "volumes"); err != nil {
		t.Fatal(err)
	}
}

// comparePolicyFile compares the namespace policy file by value: the chart
// renders it from values, without the manifest's example comments.
func comparePolicyFile(t *testing.T, got, want map[string]*unstructured.Unstructured, key string) {
	t.Helper()
	parse := func(obj *unstructured.Unstructured) any {
		if obj == nil {
			t.Fatalf("%s is missing from the charts or the manifests", key)
		}
		raw, _, _ := unstructured.NestedString(obj.Object, "data", "namespace-policy.yaml")
		var v any
		if err := yaml.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if diff := cmp.Diff(parse(want[key]), parse(got[key])); diff != "" {
		t.Errorf("%s policy differs (-manifest +chart):\n%s", key, diff)
	}
	delete(got, key)
	delete(want, key)
}

func without(items []any, field, value string) []any {
	var kept []any
	for _, item := range items {
		if m, _ := item.(map[string]any); m[field] != value {
			kept = append(kept, item)
		}
	}
	return kept
}

var imageTag = regexp.MustCompile(`[:@].*$`)

// normalize drops what the charts and ate-setup set differently by design:
// image references, which both resolve at install time, the --preview
// argument ate-setup adds at deploy time, the charts' checksum annotations,
// and helm.sh/resource-policy.
func normalize(obj *unstructured.Unstructured) map[string]any {
	o := obj.DeepCopy().Object
	if annotations, ok, _ := unstructured.NestedStringMap(o, "metadata", "annotations"); ok {
		delete(annotations, "helm.sh/resource-policy")
		setOrDelete(o, annotations, "metadata", "annotations")
	}
	if annotations, ok, _ := unstructured.NestedStringMap(o, "spec", "template", "metadata", "annotations"); ok {
		for k := range annotations {
			if strings.HasPrefix(k, "checksum/") {
				delete(annotations, k)
			}
		}
		setOrDelete(o, annotations, "spec", "template", "metadata", "annotations")
	}
	for _, list := range []string{"containers", "initContainers"} {
		containers, ok, _ := unstructured.NestedSlice(o, "spec", "template", "spec", list)
		if !ok {
			continue
		}
		for i, c := range containers {
			container, _ := c.(map[string]any)
			if image, ok := container["image"].(string); ok {
				if image == "${ENVOY_DATAPLANE_IMAGE}" {
					image = "envoy-dataplane"
				}
				container["image"] = imageTag.ReplaceAllString(path.Base(image), "")
			}
			if args, ok, _ := unstructured.NestedStringSlice(container, "args"); ok {
				var kept []any
				for _, arg := range args {
					if !strings.HasPrefix(arg, "--preview=") {
						kept = append(kept, arg)
					}
				}
				container["args"] = kept
			}
			containers[i] = container
		}
		_ = unstructured.SetNestedSlice(o, containers, "spec", "template", "spec", list)
	}
	return o
}

func setOrDelete(o map[string]any, m map[string]string, fields ...string) {
	if len(m) == 0 {
		unstructured.RemoveNestedField(o, fields...)
		return
	}
	_ = unstructured.SetNestedStringMap(o, m, fields...)
}

func objectKey(obj *unstructured.Unstructured) string {
	return obj.GetKind() + "/" + obj.GetNamespace() + "/" + obj.GetName()
}

func helmTemplate(t *testing.T, root, chart, namespace, values string) []*unstructured.Unstructured {
	t.Helper()
	objs, err := kube.DecodeManifestBytes([]byte(helmTemplateRaw(t, root, chart, namespace, values)))
	if err != nil {
		t.Fatal(err)
	}
	return objs
}

// helmTemplateRaw runs the pinned helm from hack/tools/helm.
func helmTemplateRaw(t *testing.T, root, chart, namespace, values string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "values.yaml")
	if err := os.WriteFile(file, []byte(values), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join(root, "hack/run-tool.sh"), "helm", "template", "t",
		filepath.Join(root, "manifests/charts", chart), "--namespace", namespace, "--values", file)
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Fatalf("helm template %s: %v\n%s", chart, err, exit.Stderr)
		}
		t.Fatalf("helm template %s: %v", chart, err)
	}
	return string(out)
}

func decodeFile(t *testing.T, file string) []*unstructured.Unstructured {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	objs, err := kube.DecodeManifestBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	return objs
}

func readYAML(t *testing.T, file string, v any) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, v); err != nil {
		t.Fatalf("parsing %s: %v", file, err)
	}
}

func valueOf(t *testing.T, values string, fields ...string) string {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal([]byte(values), &m); err != nil {
		t.Fatal(err)
	}
	v, _, _ := unstructured.NestedString(m, fields...)
	return v
}
