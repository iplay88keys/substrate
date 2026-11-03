# agent-substrate

Installs the rest of Agent Substrate, in the namespace of `agent-substrate-atelet`: ate-api-server, ate-idp-server, ate-controller, atenet-router, atenet-egress, the bundled PostgreSQL, the Kubernetes Secrets credential provider, the default SandboxConfig and the NetworkPolicies. It also installs the ate-api-server settings objects, which `ate-setup` creates through the API.

Install `agent-substrate-podcert`, `agent-substrate-crds` and `agent-substrate-atelet` first. See [the charts README](../README.md).

## Before you install

The chart does not create the key pools. Create them first:

```sh
go run ./cmd/ate-setup create jwt-authority-pool --context <context>
go run ./cmd/ate-setup create actor-id-ca-pool --context <context>
go run ./cmd/ate-setup create actor-id-ca-certs --context <context>
go run ./cmd/ate-setup create egress-mitm-ca-pool --context <context>
```

For an external database, set `postgres.bundled: false`. Create a Secret with `ATE_API_POSTGRES_READ_WRITE_CONNECTION_STRING`, `ATE_API_POSTGRES_OWNER_CONNECTION_STRING` and `ATE_API_POSTGRES_SCHEMA`, and set `postgres.existingSecret`. Set `postgres.ownerRole` and `postgres.readWriteRole` to the roles those connections assume. Run [`pkg/postgressetup/setup.sql`](../../../pkg/postgressetup/setup.sql) against it once, with the variables it reads:

```sh
psql "<admin connection string>" --single-transaction --set=ON_ERROR_STOP=1 \
  --set=substrate_schema=<ATE_API_POSTGRES_SCHEMA> \
  --set=substrate_owner_role=<ownerRole> --set=substrate_owner_user=<owner login> --set=substrate_owner_password=<password> \
  --set=substrate_readwrite_role=<readWriteRole> --set=substrate_readwrite_user=<runtime login> --set=substrate_readwrite_password=<password> \
  -f pkg/postgressetup/setup.sql
```

ate-api-server then mounts no PostgreSQL login certificates. Put a server CA in the Secret named by `postgres.serverCASecret` (default `postgres-server-ca`), key `server-ca.pem`, and reference `/run/postgres-server-ca/server-ca.pem` in the connection strings' `sslrootcert` parameter.

## Install

```sh
helm install agent-substrate manifests/charts/agent-substrate \
  --namespace ate-system -f values.yaml --wait
```

Use the same values file as `agent-substrate-atelet`.

## Values

These values are required:

| Value | Description |
| --- | --- |
| `storage.backend` | `s3` or `gcs`. |
| `storage.snapshotLocation` | Object store URI for snapshots. Not required with the `PerTemplateSnapshotLocation` preview gate. |
| `auth.expectedJWTIssuer` | The cluster's service account token issuer: `kubectl get --raw /.well-known/openid-configuration \| jq -r .issuer`. |
| `credentialProviders` | `[{name: k8s.io}]` installs the bundled Kubernetes Secrets provider. Other providers need an `address`. `[]` turns injection off. |

`apiServer.authz.bootstrapOwners` defaults to the shared `ate-client` ServiceAccount, so anyone who can mint a token for it is a global owner. Set your operators' own principals for a shared install. See [authorization](../../../docs/guides/authorization.md).

`atenet.dataplane: agentgateway` runs agentgateway as the router and egress gateway in place of Envoy, as `ate-setup --atenet-dataplane=agentgateway` does. `images.agentgateway` sets its image.

The images, pull secrets and pull policy work as in the other charts. `images.postgres` sets the bundled PostgreSQL image. See [the charts README](../README.md) for the `global` values.

Set ServiceAccount annotations, such as workload identity bindings, with `serviceAccounts.<name>.annotations`. [values.yaml](values.yaml) describes the rest. For each workload, `null` replicas or resources render nothing, which leaves the field to another owner.

## Differences from ate-setup

- The bundled PostgreSQL runs `setup.sql` from its `postStart` hook. `ate-setup` runs it with `kubectl exec`.
- The chart owns `k8s-credential-provider-namespace-policy`. Set policies with `k8sCredentialProvider.namespacePolicies`. `ate-setup` creates it only when it is missing.
- Workloads roll when their settings change, through checksum annotations.
- `gvisor-default` has `helm.sh/resource-policy: keep`, so `helm uninstall` leaves it. Uninstalling it with the release would hang, as ate-controller clears its finalizer.
- The microVM SandboxConfig and `--additional-egress-extproc-service` are not supported.
