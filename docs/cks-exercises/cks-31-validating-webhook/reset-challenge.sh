#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"

"${KUBECTL}" delete validatingwebhookconfiguration cks-vwc-pod-policy.os76.xyz --ignore-not-found >/dev/null 2>&1 || true
"${KUBECTL}" delete namespace cks-vwc-app cks-vwc-system --ignore-not-found >/dev/null 2>&1 || true
rm -rf "${SCRIPT_DIR}/output"

echo "==> [RESET] CKS-31 cleaned."

