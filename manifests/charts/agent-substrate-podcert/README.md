# agent-substrate-podcert

Installs `podcertificate-controller`, which signs the certificates Agent Substrate components present to each other.

The cluster must serve the PodCertificateRequest and ClusterTrustBundle APIs.

## Install

The controller reads three signer pools from Secrets in its namespace: `service-dns-ca-pool`, `pod-identity-ca-pool` and `postgres-ca-pool`. The chart does not create them. Create them first:

```sh
go run ./cmd/ate-setup create podcertificate-controller-cas --context <context>
```

For a namespace other than `podcertificate-controller-system`, add `--podcert-namespace <namespace>`.

Then install the chart. The pools must be in its namespace:

```sh
helm install agent-substrate-podcert manifests/charts/agent-substrate-podcert \
  --namespace podcertificate-controller-system --create-namespace \
  --set images.tag=<tag>
```

## Values

| Value | Default | Description |
| --- | --- | --- |
| `images.repository` | `ghcr.io/agent-substrate/substrate` | Registry path that holds the component images. |
| `images.tag` | `v<appVersion>` | Image tag. Required for a chart that is not from a release. |
| `images.pullSecrets` | `[]` | Pull secrets for every pod, merged with `global.imagePullSecrets`. |
| `images.pullPolicy` | `""` | Pull policy for every container. Empty uses `global.imagePullPolicy`. |
| `preview` | `""` | Preview gates, comma-separated. `ALL` enables all. |
| `podcertController.replicas` | `1` | `null` leaves the field to another owner. |
| `podcertController.postgresClientNamespace` | `ate-system` | Namespace of the ate-api-server that may request PostgreSQL login certificates. |
| `podcertController.postgresClients` | `[]` | Other service accounts that may request PostgreSQL login certificates, each as `namespace/service-account=username[,username]`. |
| `podcertController.workersPerSigner` | `1` | Worker goroutines per signer. |
| `podcertController.kubeAPIQPS`, `podcertController.kubeAPIBurst` | `""` | Kubernetes API client rate limits. Empty uses the controller's defaults. |
| `podcertController.resources` | `{}` | Container resources. Empty sets none. |
| `serviceAccounts.<name>.annotations` | `{}` | Annotations for the named ServiceAccount, such as workload identity bindings. |
