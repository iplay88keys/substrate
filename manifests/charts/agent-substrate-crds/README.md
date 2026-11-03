# agent-substrate-crds

Installs the Agent Substrate CustomResourceDefinitions: `workerpools.ate.dev`, `sandboxconfigs.ate.dev` and `csidriverconfigs.ate.dev`.

The CRDs are templates, so `helm upgrade` updates them. Each one has `helm.sh/resource-policy: keep`, so `helm uninstall` leaves them, and the WorkerPools and SandboxConfigs, in place.

`files/crds/` is generated. Run `hack/update/codegen.sh` after changing `api/infra/k8s/ate/v1`.

## Install

```sh
helm install agent-substrate-crds manifests/charts/agent-substrate-crds
```

## Uninstall

After `helm uninstall`, install again under the same release name to adopt the CRDs. Another release name fails, because the CRDs keep the old release's ownership annotations.

To remove the CRDs, delete them. This deletes every WorkerPool, SandboxConfig and CSIDriverConfig:

```sh
kubectl delete crd workerpools.ate.dev sandboxconfigs.ate.dev csidriverconfigs.ate.dev
```
