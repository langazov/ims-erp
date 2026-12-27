#!/usr/bin/env bash
# Deploys the ERP to a kind cluster on this computer: http://localhost:8080
# Usage: scripts/deploy-local.sh <image tag>
#        scripts/deploy-local.sh password    show the administrator's password
#        scripts/deploy-local.sh delete      remove the cluster and its data
# It uses its own kubeconfig, so the current kubectl context never changes.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
REPOSITORY="${IMAGE_REPOSITORY:-docker.io/langazov/ims-erp}"
export KUBECONFIG="$HOME/.kube/ims-erp-local"
NS=erp-system
k() { kubectl --context kind-ims-erp -n "$NS" "$@"; }

case "${1:-}" in
    "") sed -n '2,6s/^# //p' "$0"; exit 1 ;;
    password) k get secret erp-admin -o jsonpath='{.data.ERP_ADMIN_PASSWORD}' | base64 --decode; echo; exit ;;
    delete) kind delete cluster --name ims-erp; exit ;;
esac
TAG="$1"

kind get clusters 2>/dev/null | grep -qx ims-erp || kind create cluster --config "$ROOT/deployments/local/kind.yaml" --wait 120s
kubectl --context kind-ims-erp create namespace "$NS" --dry-run=client -o yaml | kubectl --context kind-ims-erp apply -f -

# Random secrets, made once and kept inside the cluster
k get secret erp-system-secrets >/dev/null 2>&1 || k create secret generic erp-system-secrets \
    --from-literal=ERP_AUTH_JWT_SECRET="$(openssl rand -hex 32)" --from-literal=ERP_MONGODB_URI=mongodb://mongodb:27017
k get secret erp-admin >/dev/null 2>&1 || k create secret generic erp-admin \
    --from-literal=ERP_ADMIN_PASSWORD="$(openssl rand -hex 12)Aa1!"

k apply -f "$ROOT/deployments/local/support.yaml"
k rollout status statefulset/mongodb statefulset/redis statefulset/nats --timeout=300s

# The chart without its bundled databases, which support.yaml replaces
CHART="$(mktemp -d)"
trap 'rm -rf "$CHART"' EXIT
cp -R "$ROOT/deployments/helm/erp-system/." "$CHART"
sed -i.bak '/^dependencies:/,$d' "$CHART/Chart.yaml"

# The images may be private, so Docker, which is signed in, gets them and passes them on
PLATFORM="linux/$(docker version --format '{{.Server.Arch}}')"
SETTINGS=()
IMAGES=()
while read -r key name; do
    image="$REPOSITORY-$name:$TAG"
    docker image inspect "$image" >/dev/null 2>&1 || docker pull -q "$image"
    IMAGES+=("$image")
    SETTINGS+=(--set "$key.image.repository=$REPOSITORY-$name" --set-string "$key.image.tag=$TAG"
        --set "$key.image.pullPolicy=IfNotPresent" --set "$key.replicaCount=1")
done <<'LIST'
apiGateway api-gateway
authService auth-service
clientQueryService client-query-service
clientCommandService client-command-service
inventoryService inventory-service
productService product-service
orderService order-service
warehouseService warehouse-service
paymentService payment-service
invoiceService invoice-service
analyticsService analytics-service
documentService document-service
frontend frontend
LIST
docker save --platform "$PLATFORM" "${IMAGES[@]}" |
    docker exec -i ims-erp-control-plane ctr --namespace k8s.io images import --platform "$PLATFORM" - >/dev/null
k delete pod -l app.kubernetes.io/part-of=erp-system --field-selector=status.phase=Pending --ignore-not-found >/dev/null
# Settings of this computer, which git ignores, for example config.authy
[ ! -f "$ROOT/deployments/local/values.yaml.local" ] || SETTINGS+=(-f "$ROOT/deployments/local/values.yaml.local")
helm upgrade --install erp-system "$CHART" --kube-context kind-ims-erp -n "$NS" "${SETTINGS[@]}" \
    --set config.environment=development --set config.publicURL=http://localhost:8080 --set config.redisAddresses=redis:6379 \
    --set config.natsURLs=nats://nats:4222 --wait --timeout 3m
k rollout status deployment/entry --timeout=120s

# Create the administrator; an existing one is left alone
k delete job seed-admin --ignore-not-found
k apply -f - <<JOB
apiVersion: batch/v1
kind: Job
metadata:
  name: seed-admin
spec:
  backoffLimit: 2
  template:
    spec:
      restartPolicy: Never
      containers:
        - name: seed-admin
          image: $REPOSITORY-auth-service:$TAG
          command: [seed-admin]
          env:
            - name: MONGODB_URI
              value: mongodb://mongodb:27017
            - name: ERP_ADMIN_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: erp-admin
                  key: ERP_ADMIN_PASSWORD
JOB
k wait --for=condition=complete job/seed-admin --timeout=90s
echo "Ready: http://localhost:8080, sign in as admin@erp.local. Password: scripts/deploy-local.sh password"
