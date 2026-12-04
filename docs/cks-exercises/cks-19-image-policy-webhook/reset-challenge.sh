#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"

"${KUBECTL}" delete namespace cks-supply --ignore-not-found --wait=false
rm -rf "${SCRIPT_DIR}/output"

echo "==> [RESET] CKS-19 cleaned."

