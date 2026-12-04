#!/usr/bin/env bash
set -euo pipefail

case "${1:-1}" in
  1)
    echo "Hint 1: Pin Deployment digest-app with @sha256:..., set defaultAllow: false in ./output/admission/admission-config.yaml, and add ImagePolicyWebhook + --admission-control-config-file=/etc/kubernetes/admission/admission-config.yaml to ./output/admission/kube-apiserver.yaml."
    ;;
  2)
    echo "Hint 2: Write the cosign verify command (with --key cosign.pub or --certificate-identity-regexp + --certificate-oidc-issuer) into ./output/cosign-verify.txt."
    ;;
  *)
    echo "Review ./README.md for the full requirements and Kubernetes / Cosign documentation links."
    ;;
esac

