#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"
ADMISSION_DIR="${ADMISSION_DIR:-/etc/kubernetes/admission}"
CERTS_DIR="${CERTS_DIR:-${ADMISSION_DIR}/certs}"
MANIFESTS_DIR="${MANIFESTS_DIR:-/etc/kubernetes/manifests}"
STATIC_POD_MANIFEST="${MANIFESTS_DIR}/image-policy-webhook.yaml"
WEBHOOK_KUBECONFIG="${ADMISSION_DIR}/webhook-kubeconfig.yaml"

SUDO=""
if [[ "${EUID}" -ne 0 ]]; then
  SUDO="sudo"
fi

"${KUBECTL}" delete namespace cks-supply --ignore-not-found --wait=false
rm -rf "${SCRIPT_DIR}/output"

if ${SUDO} test -f "${ADMISSION_DIR}/.cks-19-managed-manifest"; then
  ${SUDO} rm -f "${STATIC_POD_MANIFEST}" "${ADMISSION_DIR}/.cks-19-managed-manifest"
fi

if ${SUDO} test -f "${ADMISSION_DIR}/.cks-19-managed-kubeconfig"; then
  ${SUDO} rm -f "${WEBHOOK_KUBECONFIG}" "${ADMISSION_DIR}/.cks-19-managed-kubeconfig"
fi

if ${SUDO} test -f "${ADMISSION_DIR}/.cks-19-managed-certs"; then
  ${SUDO} rm -f \
    "${CERTS_DIR}/ca.crt" \
    "${CERTS_DIR}/server.crt" \
    "${CERTS_DIR}/server.key" \
    "${CERTS_DIR}/client.crt" \
    "${CERTS_DIR}/client.key" \
    "${ADMISSION_DIR}/.cks-19-managed-certs"
fi

echo "==> [RESET] CKS-19 cleaned."
