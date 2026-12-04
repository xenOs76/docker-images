#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"
WEBHOOK_IMAGE="${WEBHOOK_IMAGE:-ghcr.io/xenos76/docker-images/validating-webhook:latest}"
IMAGE_PULL_SECRET="${IMAGE_PULL_SECRET:-}"
OUT="${SCRIPT_DIR}/output"

SYSTEM_NS="cks-vwc-system"
APP_NS="cks-vwc-app"
SERVICE="validating-webhook"
SECRET_NAME="validating-webhook-tls"
WEBHOOK_CONFIG="cks-vwc-pod-policy.os76.xyz"

# Clean any prior ValidatingWebhookConfiguration first so staging cannot be blocked.
"${KUBECTL}" delete validatingwebhookconfiguration "${WEBHOOK_CONFIG}" --ignore-not-found >/dev/null 2>&1 || true

rm -rf "${OUT}"
mkdir -p "${OUT}/certs"

# Create and label lab namespaces.
"${KUBECTL}" create namespace "${SYSTEM_NS}" --dry-run=client -o yaml | "${KUBECTL}" apply -f - >/dev/null
"${KUBECTL}" label namespace "${SYSTEM_NS}" cks-lab=true --overwrite >/dev/null

"${KUBECTL}" create namespace "${APP_NS}" --dry-run=client -o yaml | "${KUBECTL}" apply -f - >/dev/null
"${KUBECTL}" label namespace "${APP_NS}" cks-lab=true admission.os76.xyz/enforce=true --overwrite >/dev/null

# Generate self-signed CA and server TLS certificate with Service DNS SANs.
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

cat >"${TMP_DIR}/ext.cnf" <<EOF
[req]
distinguished_name = req_distinguished_name
prompt = no

[req_distinguished_name]
CN = ${SERVICE}.${SYSTEM_NS}.svc

[v3_ext]
basicConstraints = CA:FALSE
keyUsage = critical, digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = @alt_names

[alt_names]
DNS.1 = ${SERVICE}
DNS.2 = ${SERVICE}.${SYSTEM_NS}
DNS.3 = ${SERVICE}.${SYSTEM_NS}.svc
DNS.4 = ${SERVICE}.${SYSTEM_NS}.svc.cluster.local
EOF

openssl genrsa -out "${TMP_DIR}/ca.key" 2048 2>/dev/null
openssl req -x509 -new -nodes -key "${TMP_DIR}/ca.key" -sha256 -days 365 \
  -subj "/CN=${SERVICE}-ca" \
  -out "${TMP_DIR}/ca.crt" 2>/dev/null

openssl genrsa -out "${TMP_DIR}/tls.key" 2048 2>/dev/null
openssl req -new -key "${TMP_DIR}/tls.key" -config "${TMP_DIR}/ext.cnf" \
  -out "${TMP_DIR}/tls.csr" 2>/dev/null

openssl x509 -req -in "${TMP_DIR}/tls.csr" \
  -CA "${TMP_DIR}/ca.crt" -CAkey "${TMP_DIR}/ca.key" -CAcreateserial \
  -out "${TMP_DIR}/tls.crt" -days 365 -sha256 \
  -extfile "${TMP_DIR}/ext.cnf" -extensions v3_ext 2>/dev/null

cp "${TMP_DIR}/ca.crt" "${OUT}/certs/ca.crt"
chmod 0644 "${OUT}/certs/ca.crt"

# Create/update TLS Secret for the webhook server.
"${KUBECTL}" -n "${SYSTEM_NS}" create secret tls "${SECRET_NAME}" \
  --cert="${TMP_DIR}/tls.crt" \
  --key="${TMP_DIR}/tls.key" \
  --dry-run=client -o yaml | "${KUBECTL}" apply -f - >/dev/null

IMAGE_PULL_SNIPPET=""
if [[ -n "${IMAGE_PULL_SECRET}" ]]; then
  IMAGE_PULL_SNIPPET="$(printf '\n      imagePullSecrets:\n        - name: %s' "${IMAGE_PULL_SECRET}")"
fi

# Deploy hardened validating-webhook Deployment (initial minimal policy) and Service.
"${KUBECTL}" apply -f - >/dev/null <<EOF
apiVersion: v1
kind: ServiceAccount
metadata:
  name: ${SERVICE}
  namespace: ${SYSTEM_NS}
  labels:
    app.kubernetes.io/name: ${SERVICE}
automountServiceAccountToken: false
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ${SERVICE}
  namespace: ${SYSTEM_NS}
  labels:
    app.kubernetes.io/name: ${SERVICE}
spec:
  replicas: 1
  selector:
    matchLabels:
      app.kubernetes.io/name: ${SERVICE}
  template:
    metadata:
      labels:
        app.kubernetes.io/name: ${SERVICE}
    spec:
      serviceAccountName: ${SERVICE}
      automountServiceAccountToken: false${IMAGE_PULL_SNIPPET}
      securityContext:
        runAsNonRoot: true
        runAsUser: 65532
        runAsGroup: 65532
        fsGroup: 65532
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: webhook
          image: ${WEBHOOK_IMAGE}
          imagePullPolicy: IfNotPresent
          args:
            - --addr=:8443
            - --tls-cert-file=/etc/webhook/certs/tls.crt
            - --tls-key-file=/etc/webhook/certs/tls.key
            - --required-labels=app.kubernetes.io/name
            - --disallow-latest-tag=false
            - --audit-only=true
          ports:
            - name: https
              containerPort: 8443
              protocol: TCP
          livenessProbe:
            httpGet:
              path: /healthz
              port: https
              scheme: HTTPS
            initialDelaySeconds: 5
            periodSeconds: 10
            timeoutSeconds: 2
          readinessProbe:
            httpGet:
              path: /readyz
              port: https
              scheme: HTTPS
            initialDelaySeconds: 3
            periodSeconds: 5
            timeoutSeconds: 2
          resources:
            requests:
              cpu: 25m
              memory: 32Mi
            limits:
              cpu: 200m
              memory: 128Mi
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop:
                - ALL
          volumeMounts:
            - name: tls-certs
              mountPath: /etc/webhook/certs
              readOnly: true
      volumes:
        - name: tls-certs
          secret:
            secretName: ${SECRET_NAME}
            defaultMode: 0400
---
apiVersion: v1
kind: Service
metadata:
  name: ${SERVICE}
  namespace: ${SYSTEM_NS}
  labels:
    app.kubernetes.io/name: ${SERVICE}
spec:
  type: ClusterIP
  selector:
    app.kubernetes.io/name: ${SERVICE}
  ports:
    - name: https
      port: 443
      targetPort: https
      protocol: TCP
EOF

"${KUBECTL}" -n "${SYSTEM_NS}" rollout status "deployment/${SERVICE}" --timeout=90s >/dev/null

echo "==> [READY] CKS-31 staged."
echo "    - Webhook Deployment & Service running in namespace '${SYSTEM_NS}' (image: ${WEBHOOK_IMAGE})."
echo "    - CA certificate staged at: ${OUT}/certs/ca.crt"
echo "    - Target enforcement namespace '${APP_NS}' created (labeled admission.os76.xyz/enforce=true)."

