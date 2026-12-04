#!/usr/bin/env bash
# Generate a self-signed CA and server TLS certificate for the validating webhook
# when cert-manager is not installed in the cluster.
#
# Usage:
#   ./deploy/scripts/gen-certs.sh                 # writes certs into ./certs and prints kubectl commands
#   ./deploy/scripts/gen-certs.sh --apply         # creates/updates TLS Secret and patches ValidatingWebhookConfiguration
set -euo pipefail

NAMESPACE="${NAMESPACE:-validating-webhook}"
SERVICE="${SERVICE:-validating-webhook}"
SECRET_NAME="${SECRET_NAME:-validating-webhook-tls}"
WEBHOOK_CONFIG="${WEBHOOK_CONFIG:-validating-webhook.os76.xyz}"
DAYS="${DAYS:-365}"
APPLY=false

if [[ "${1:-}" == "--apply" ]]; then
  APPLY=true
fi

TMPDIR="$(mktemp -d)"
trap 'rm -rf "${TMPDIR}"' EXIT

cat >"${TMPDIR}/ext.cnf" <<EOF
[req]
distinguished_name = req_distinguished_name
prompt = no

[req_distinguished_name]
CN = ${SERVICE}.${NAMESPACE}.svc

[v3_ext]
basicConstraints = CA:FALSE
keyUsage = critical, digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = @alt_names

[alt_names]
DNS.1 = ${SERVICE}
DNS.2 = ${SERVICE}.${NAMESPACE}
DNS.3 = ${SERVICE}.${NAMESPACE}.svc
DNS.4 = ${SERVICE}.${NAMESPACE}.svc.cluster.local
EOF

openssl genrsa -out "${TMPDIR}/ca.key" 2048 2>/dev/null
openssl req -x509 -new -nodes -key "${TMPDIR}/ca.key" -sha256 -days "${DAYS}" \
  -subj "/CN=${SERVICE}-ca" \
  -out "${TMPDIR}/ca.crt" 2>/dev/null

openssl genrsa -out "${TMPDIR}/tls.key" 2048 2>/dev/null
openssl req -new -key "${TMPDIR}/tls.key" -config "${TMPDIR}/ext.cnf" \
  -out "${TMPDIR}/tls.csr" 2>/dev/null

openssl x509 -req -in "${TMPDIR}/tls.csr" \
  -CA "${TMPDIR}/ca.crt" -CAkey "${TMPDIR}/ca.key" -CAcreateserial \
  -out "${TMPDIR}/tls.crt" -days "${DAYS}" -sha256 \
  -extfile "${TMPDIR}/ext.cnf" -extensions v3_ext 2>/dev/null

CA_BUNDLE="$(base64 <"${TMPDIR}/ca.crt" | tr -d '\n')"

if [[ "${APPLY}" == "true" ]]; then
  kubectl create namespace "${NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -
  kubectl -n "${NAMESPACE}" create secret tls "${SECRET_NAME}" \
    --cert="${TMPDIR}/tls.crt" \
    --key="${TMPDIR}/tls.key" \
    --dry-run=client -o yaml | kubectl apply -f -
  kubectl patch validatingwebhookconfiguration "${WEBHOOK_CONFIG}" \
    --type='json' \
    -p="[{\"op\":\"replace\",\"path\":\"/webhooks/0/clientConfig/caBundle\",\"value\":\"${CA_BUNDLE}\"}]"
  echo "TLS secret ${NAMESPACE}/${SECRET_NAME} and caBundle on ${WEBHOOK_CONFIG} updated."
else
  OUT_DIR="${OUT_DIR:-./certs}"
  mkdir -p "${OUT_DIR}"
  cp "${TMPDIR}/ca.crt" "${TMPDIR}/tls.crt" "${TMPDIR}/tls.key" "${OUT_DIR}/"
  chmod 600 "${OUT_DIR}/tls.key"
  printf '%s\n' "${CA_BUNDLE}" >"${OUT_DIR}/ca.bundle.b64"
  cat <<EOF
Generated certificates in ${OUT_DIR}/ (do not commit tls.key to Git).

To create the TLS Secret and patch ValidatingWebhookConfiguration:
  kubectl -n ${NAMESPACE} create secret tls ${SECRET_NAME} \\
    --cert=${OUT_DIR}/tls.crt --key=${OUT_DIR}/tls.key \\
    --dry-run=client -o yaml | kubectl apply -f -

  kubectl patch validatingwebhookconfiguration ${WEBHOOK_CONFIG} \\
    --type='json' \\
    -p='[{"op":"replace","path":"/webhooks/0/clientConfig/caBundle","value":"$(cat "${OUT_DIR}/ca.bundle.b64")"}]'
EOF
fi

