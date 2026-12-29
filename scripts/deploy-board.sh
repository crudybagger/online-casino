#!/usr/bin/env bash
# Release an immutable image to an explicitly selected private cluster.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${BOARD_IMAGE:?set BOARD_IMAGE to registry/repository@sha256:digest}"
[[ $BOARD_IMAGE =~ ^[a-z0-9][a-z0-9.:_/-]*@sha256:[a-f0-9]{64}$ ]] || {
  echo "Expected an immutable registry image digest" >&2
  exit 2
}
render() {
  sed "s|image: IMAGE_REF|image: $BOARD_IMAGE|" "deploy/$1.yaml"
}
if [[ ${1:-} == render ]]; then
  render migrate
  echo ---
  render board
  exit
fi
[[ ${1:-} == apply ]] || { echo "Usage: $0 render|apply" >&2; exit 2; }
: "${KUBE_CONTEXT:?set KUBE_CONTEXT}" "${NAMESPACE:?set NAMESPACE}"
k=(kubectl --context "$KUBE_CONTEXT" --namespace "$NAMESPACE")
"${k[@]}" get secret rollroom-migration rollroom-runtime -o name
render migrate | "${k[@]}" create --dry-run=server -f - -o name
render board | "${k[@]}" apply --dry-run=server -f -
job=$(render migrate | "${k[@]}" create -f - -o name)
"${k[@]}" wait --for=condition=complete --timeout=200s "$job"
render board | "${k[@]}" apply -f -
"${k[@]}" rollout status deployment/rollroom --timeout=330s
