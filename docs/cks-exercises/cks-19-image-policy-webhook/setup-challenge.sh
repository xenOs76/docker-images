#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"
ADM="${SCRIPT_DIR}/output/admission"

rm -rf "${SCRIPT_DIR}/output"
mkdir -p "${ADM}"

cat <<'EOF' > "${ADM}/kube-apiserver.yaml"
apiVersion: v1
kind: Pod
metadata:
  name: kube-apiserver
  namespace: kube-system
spec:
  containers:
    - name: kube-apiserver
      image: registry.k8s.io/kube-apiserver:v1.35.0
      command:
        - kube-apiserver
        - --enable-admission-plugins=NodeRestriction
EOF

cat <<'EOF' > "${ADM}/admission-config.yaml"
apiVersion: apiserver.config.k8s.io/v1
kind: AdmissionConfiguration
plugins:
  - name: ImagePolicyWebhook
    configuration:
      imagePolicy:
        kubeConfigFile: /etc/kubernetes/admission/webhook-kubeconfig.yaml
        allowTTL: 50
        denyTTL: 50
        retryBackoff: 500
        defaultAllow: true
EOF

"${KUBECTL}" create namespace cks-supply --dry-run=client -o yaml | "${KUBECTL}" apply -f -
"${KUBECTL}" -n cks-supply create deployment digest-app \
  --image=nginx:1.31.9-alpine-perl \
  --dry-run=client -o yaml | "${KUBECTL}" apply -f -

echo "==> [READY] CKS-19 staged in namespace cks-supply and ./output/admission/."

