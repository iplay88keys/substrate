# Helm charts

Agent Substrate installs as four charts. Install and upgrade them in this order, and wait for each one:

1. [`agent-substrate-podcert`](agent-substrate-podcert/), in `podcertificate-controller-system`.
2. [`agent-substrate-crds`](agent-substrate-crds/).
3. [`agent-substrate-atelet`](agent-substrate-atelet/), in `ate-system`.
4. [`agent-substrate`](agent-substrate/), in `ate-system`.

On an upgrade, update every WorkerPool's `spec.workerImage` after step 3 and before step 4. Roll back in the reverse order. See the [version skew policy](../../docs/reference/version-skew-policy.md).

The charts have no Namespace objects. Install with `--create-namespace`.

`agent-substrate-atelet` and `agent-substrate` share `images`, `preview`, `storage` and `telemetry`. Pass the same values file to both.

For large clusters, also pass [values-large.yaml](values-large.yaml) to every chart, after your own values file. It matches `ate-setup --cluster-size=size10` and assumes a node dedicated to the bundled PostgreSQL.

The charts that run images also read three `global` values. Following common Helm practice, a parent chart sets them once for all of its subcharts:

| Value | Description |
| --- | --- |
| `global.imageRegistry` | Registry for every image, such as an air-gap mirror. It replaces each image's registry and keeps its path and tag or digest. |
| `global.imagePullSecrets` | Merged with each chart's `images.pullSecrets`. |
| `global.imagePullPolicy` | Used when a chart's `images.pullPolicy` is empty. |

## Telemetry

`agent-substrate-atelet` writes the `telemetry` values to the `ate-otel-config` ConfigMap. Every Substrate component in `ate-system` reads it. `telemetry.otlpEndpoint` sets the collector for every signal. Put other standard variables in `telemetry.env`:

| Variable | Values | Default |
| --- | --- | --- |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | Standard samplers, such as `parentbased_traceidratio` with a ratio | Parent-based, 0.1 on the control plane, 0.01 on atenet |
| `OTEL_TRACES_EXPORTER` | `otlp` or `none` | `otlp` |
| `OTEL_METRICS_EXPORTER` | `otlp`, `prometheus` or `none`. `prometheus` serves the scraped endpoint | `otlp`, plus `prometheus` on components that serve `/metrics` |
| `OTEL_LOGS_EXPORTER` | `otlp`, `console` or `none`. Exports actor events | `none` |
| `OTEL_METRIC_EXPORT_INTERVAL`, `OTEL_METRIC_EXPORT_TIMEOUT` | Milliseconds | SDK defaults |

ate-controller passes the sampler and metric export variables on to the workers. Workers take their exporters from `telemetry.workerExporters`, not from the variables above.

atenet-router's Envoy sends its spans to the same endpoint. It needs a plaintext `http://` collector, and skips Envoy tracing otherwise.
