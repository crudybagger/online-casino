# Local guest containers and Kubernetes demo

For the persistent account service, three databases, Stripe sandbox, CI, and private rollout, use the [private board runbook](private-board.md). The instructions below run the guest demo only.

> Research/demo only. This application deliberately includes biased game configurations
> and a play-credit top-up endpoint. Do not expose it publicly or use it for real money.

## Prerequisites

- Podman (or Docker) to build images; a Kubernetes cluster and `kubectl` to deploy them.
- Access to a registry, or a cluster that can load locally built images. The example
  image names use `localhost/casino-*:local` and `imagePullPolicy: IfNotPresent`;
  on remote clusters,
  push images to a registry and change both Deployment image names before applying.
- Optional: generate research reports before building the dashboard image (`make demo`
  and/or `make demo-biased`). This requires CMake, C++20, Python 3.12 and `uv`.
  Without reports, the dashboard displays its empty-state message.
- The cluster must be able to pull `docker.io/prom/prometheus:v2.55.1` and the base images
  used in the Dockerfiles when building.

For a local Minikube cluster, start it first (for example,
`minikube start --driver=podman --container-runtime=cri-o`) and verify `kubectl get nodes` shows
a Ready node. Rootless Podman setups may require extra network configuration; see
the troubleshooting note below.

## Build images

From the repository root:

```sh
podman build -f board/Dockerfile -t localhost/casino-board:local .
podman build -f dashboard/Dockerfile -t localhost/casino-dashboard:local .
```

The dashboard build embeds a **snapshot** of `reports/*.json` in
`/api/reports.json`; rebuild and redeploy after generating new reports. The board
image includes the board's existing standalone web page at `/`; the React dashboard
is a different frontend and does not communicate with the board API.

With Podman, export Docker-compatible archives and load them into Minikube:

```sh
podman save --format docker-archive -o casino-board.tar localhost/casino-board:local
podman save --format docker-archive -o casino-dashboard.tar localhost/casino-dashboard:local
minikube image load casino-board.tar
minikube image load casino-dashboard.tar
```

For kind, use the same archives with:

```sh
kind load image-archive casino-board.tar casino-dashboard.tar
```

For other clusters, push both images to a registry and update `k8s/board.yaml`
and `k8s/dashboard.yaml` accordingly. If using a local image store visible to your
cluster, you can load images directly instead. Remove the temporary archives after
loading them.

## Deploy and inspect

```sh
kubectl apply -f k8s/
kubectl rollout status deployment/casino-board
kubectl rollout status deployment/casino-dashboard
kubectl rollout status deployment/casino-prometheus
kubectl get pods,services
```

The board and dashboard use NodePorts `30080` and `30081` respectively. If the
Minikube node IP is accessible from your machine, open:

```sh
echo "Board:     http://$(minikube ip):30080/"
echo "Dashboard: http://$(minikube ip):30081/"
```

In a rootless Podman Minikube installation, the node IP may not be reachable
directly. Instead, run `minikube service casino-board --url` and
`minikube service casino-dashboard --url` in separate terminals and open the
localhost URLs printed by those commands; keep the commands running while testing.
The tunnel port is assigned dynamically each time.

Alternatively, forward all three Services in separate terminals:

```sh
kubectl port-forward service/casino-dashboard 8081:8080
kubectl port-forward service/casino-board 8080:8080
kubectl port-forward service/casino-prometheus 9090:9090
```

Open the dashboard at `http://localhost:8081`, the standalone board at
`http://localhost:8080`, and Prometheus at `http://localhost:9090/targets`.
Check `http://localhost:8080/healthz`, `/readyz` and `/metrics`; Prometheus
scrapes `casino-board:8080/metrics` every 15 seconds. Only the backend exposes
application metrics; the static dashboard has no metrics endpoint. Prometheus
stays ClusterIP-only and is accessible through the port-forward shown above.
NodePorts are for local testing, not public exposure; remove or restrict them
before deploying to a shared network.

## Limitations

- The board's guest sessions, wallets and rounds are held in memory: **one replica**
  only. Restarts and rollouts erase all state. `Recreate` avoids temporarily running
  two independent boards during updates. Persistence and multi-replica operation
  use the separate deployment in `deploy/`.
- Prometheus uses `emptyDir` for local/demo monitoring. Collected metrics disappear
  when its pod is replaced; use a PVC and appropriate permissions for durable data.
- The manifest sets `BOARD_ENV=development` to allow HTTP-only localhost testing.
  Production mode requires the three databases, verified TLS and an explicit HTTPS origin. Do not treat this
  example as a production-safe deployment.
- No frontend-to-board proxy is configured. The React dashboard reads only bundled
  research reports; the board serves its own separate browser page and API.

## Minikube networking troubleshooting

If the deployments are Ready but Prometheus reports `up{job="casino-board"}=0`,
check the target error at `/targets`, then test DNS and pod connectivity with
`kubectl exec deployment/casino-dashboard -- wget -T 5 -O - http://casino-board:8080/healthz`.
On one rootless Podman/CRI-O Minikube setup,
the Minikube node's `FORWARD` policy blocked traffic **between pods**, including
CoreDNS. A temporary fix for that local single-node cluster was:

```sh
minikube ssh -- 'sudo iptables -I FORWARD 1 -s 10.244.0.0/16 -d 10.244.0.0/16 -j ACCEPT'
```

Only use this if your Minikube pod subnet is `10.244.0.0/16` and you confirmed
that forwarding is the cause. This changes the local cluster's firewall, not the
application, and may be lost when Minikube restarts. Prefer correcting the cluster
network/CNI configuration for any persistent or shared environment.