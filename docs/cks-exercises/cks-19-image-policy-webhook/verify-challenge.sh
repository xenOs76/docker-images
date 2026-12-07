#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUT="${SCRIPT_DIR}/output"
KUBECTL="${KUBECTL:-kubectl}"
FAILURES=0

pass() { echo -e "\033[0;32m[PASS]\033[0m $*"; }
fail() { echo -e "\033[0;31m[FAIL]\033[0m $*"; FAILURES=$((FAILURES + 1)); }

IMG="$("${KUBECTL}" -n cks-supply get deploy digest-app -o jsonpath='{.spec.template.spec.containers[0].image}' 2>/dev/null || true)"
if [[ "${IMG}" == *"@sha256:"* ]]; then
  pass "Deployment digest-app pins immutable @sha256: digest"
else
  fail "Deployment digest-app image '${IMG}' does not use @sha256: digest"
fi

if [[ -f "${OUT}/admission/admission-config.yaml" ]] && grep -q "defaultAllow: false" "${OUT}/admission/admission-config.yaml"; then
  pass "admission-config.yaml enforces fail-closed defaultAllow: false"
else
  fail "admission-config.yaml missing or still has defaultAllow: true"
fi

if [[ -f "${OUT}/admission/kube-apiserver.yaml" ]] && \
   grep -qE -- "--enable-admission-plugins=.*NodeRestriction" "${OUT}/admission/kube-apiserver.yaml" && \
   grep -qE -- "--enable-admission-plugins=.*ImagePolicyWebhook" "${OUT}/admission/kube-apiserver.yaml" && \
   grep -q -- "--admission-control-config-file=/etc/kubernetes/admission/admission-config.yaml" "${OUT}/admission/kube-apiserver.yaml"; then
  pass "kube-apiserver.yaml enables ImagePolicyWebhook (preserving NodeRestriction) and sets --admission-control-config-file"
else
  fail "kube-apiserver.yaml missing ImagePolicyWebhook, NodeRestriction, or --admission-control-config-file"
fi

if [[ -s "${OUT}/cosign-verify.txt" ]] && grep -q "cosign verify" "${OUT}/cosign-verify.txt" && \
   grep -qE -- "(--key|--certificate-identity)" "${OUT}/cosign-verify.txt"; then
  pass "cosign-verify.txt documents cosign verify command"
else
  fail "cosign-verify.txt missing or incomplete"
fi

[[ "${FAILURES}" -eq 0 ]]

