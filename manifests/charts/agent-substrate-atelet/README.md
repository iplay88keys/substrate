# agent-substrate-atelet

Installs atelet, the Agent Substrate node agent, as a DaemonSet with its object store plugin. It also installs the `ate-node-critical` PriorityClass and the `ate-otel-config` ConfigMap that every control plane component reads.

Install `agent-substrate-podcert` and `agent-substrate-crds` first.

## Install

Install it in the namespace you install `agent-substrate` in. Pass the same values file to `agent-substrate`, because `images`, `preview`, `storage` and `telemetry` are shared:

```sh
helm install agent-substrate-atelet manifests/charts/agent-substrate-atelet \
  --namespace ate-system --create-namespace \
  -f values.yaml --wait --timeout <timeout>
```

atelet rolls one node at a time, and each node can take up to about 6 minutes. Set `--timeout` for the number of nodes.

## Values

| Value | Default | Description |
| --- | --- | --- |
| `images.repository` | `ghcr.io/agent-substrate/substrate` | Registry path that holds the component images. |
| `images.tag` | `v<appVersion>` | Image tag. Required for a chart that is not from a release. |
| `images.pullSecrets` | `[]` | Pull secrets for every pod, merged with `global.imagePullSecrets`. |
| `images.pullPolicy` | `""` | Pull policy for every container. Empty uses `global.imagePullPolicy`. |
| `preview` | `""` | Preview gates, comma-separated. `ALL` enables all. |
| `storage.backend` | none | `s3` or `gcs`. Required. |
| `storage.pluginImage` | the release's `objectstore-plugin` | Object store plugin image. |
| `storage.env` | `[]` | Extra plugin environment, such as the `AWS_*` variables for S3. |
| `telemetry.otlpEndpoint` | `""` | Sets `OTEL_EXPORTER_OTLP_ENDPOINT`. |
| `telemetry.workerExporters.{logs,traces,metrics}` | `""` | Sets `ATE_WORKER_OTEL_{LOGS,TRACES,METRICS}_EXPORTER`. |
| `telemetry.env` | `{}` | Extra `ate-otel-config` keys, such as standard `OTEL_*` variables. |
| `atelet.extraArgs` | `[]` | Arguments appended after the chart's. Repeating a single-value flag overrides the chart's value. A list flag adds to it. |
| `atelet.extraEnv` | `[]` | Environment variables appended to atelet's. |
| `atelet.extraTolerations` | `[]` | Tolerations appended to atelet's, for the taints of node pools that run workers. atelet must run on every node that runs workers. |
| `atelet.resources` | 50m CPU, 128Mi memory requests | `null` omits resources; `{}` retains defaults. |
| `atelet.objectstorePlugin.resources` | 50m CPU, 128Mi memory requests | `null` omits resources; `{}` retains defaults. |
| `atelet.imageCredentialProvider.enabled` | `false` | Mounts the node's kubelet image credential provider into atelet. |
| `atelet.imageCredentialProvider.binDir` | `""` | Host directory of the provider binaries. Required when enabled. |
| `atelet.imageCredentialProvider.configFile` | `""` | Host path of the provider config. Set this or `config` when enabled. |
| `atelet.imageCredentialProvider.config` | `""` | The provider config itself, rendered into the `atelet-image-credential-provider` ConfigMap. Set this or `configFile` when enabled. |
| `serviceAccounts.<name>.annotations` | `{}` | Annotations for the named ServiceAccount, such as workload identity bindings. |
