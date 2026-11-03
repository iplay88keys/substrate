# Helm charts

Agent Substrate installs as four charts. Install and upgrade them in this order, and wait for each one:

1. [`agent-substrate-podcert`](agent-substrate-podcert/), in `podcertificate-controller-system`.
2. [`agent-substrate-crds`](agent-substrate-crds/).
3. [`agent-substrate-atelet`](agent-substrate-atelet/), in `ate-system`.
4. [`agent-substrate`](agent-substrate/), in `ate-system`.

On an upgrade, update every WorkerPool's `spec.workerImage` after step 3 and before step 4. Roll back in the reverse order. See the [version skew policy](../../docs/reference/version-skew-policy.md).

The charts have no Namespace objects. Install with `--create-namespace`.

`agent-substrate-atelet` and `agent-substrate` share `images`, `preview`, `storage` and `telemetry`. Pass the same values file to both.
