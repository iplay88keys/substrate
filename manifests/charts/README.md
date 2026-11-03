# Helm charts

Agent Substrate installs as four charts. Install and upgrade them in this order, and wait for each one:

1. [`agent-substrate-podcert`](agent-substrate-podcert/), in `podcertificate-controller-system`.
2. [`agent-substrate-crds`](agent-substrate-crds/).
3. [`agent-substrate-atelet`](agent-substrate-atelet/), in `ate-system`.
4. [`agent-substrate`](agent-substrate/), in `ate-system`.

On an upgrade, update every WorkerPool's `spec.workerImage` after step 3 and before step 4. Roll back in the reverse order. See the [version skew policy](../../docs/reference/version-skew-policy.md).

The charts have no Namespace objects. Install with `--create-namespace`.

`agent-substrate-atelet` and `agent-substrate` share `images`, `preview`, `storage` and `telemetry`. Pass the same values file to both.

The charts that run images also read three `global` values. Following common Helm practice, a parent chart sets them once for all of its subcharts:

| Value | Description |
| --- | --- |
| `global.imageRegistry` | Registry for every image, such as an air-gap mirror. It replaces each image's registry and keeps its path and tag or digest. |
| `global.imagePullSecrets` | Merged with each chart's `images.pullSecrets`. |
| `global.imagePullPolicy` | Used when a chart's `images.pullPolicy` is empty. |
