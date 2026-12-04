#!/usr/bin/env bash
set -euo pipefail

case "${1:-1}" in
  1)
    echo "Hint 1: Edit or patch deploy/validating-webhook in namespace cks-vwc-system so its container args include --required-labels=app.kubernetes.io/name,team, --disallow-latest-tag=true, and --allowed-registries=ghcr.io/xenos76,registry.k8s.io."
    ;;
  2)
    echo "Hint 2: Encode ./output/certs/ca.crt as a single line with 'base64 -w0 < ./output/certs/ca.crt' and put that value in webhooks[0].clientConfig.caBundle of ValidatingWebhookConfiguration 'cks-vwc-pod-policy.os76.xyz'."
    ;;
  3)
    echo "Hint 3: Set failurePolicy: Fail, sideEffects: None, admissionReviewVersions: [v1], clientConfig.service (namespace: cks-vwc-system, name: validating-webhook, path: /validate, port: 443), and namespaceSelector.matchLabels: {admission.os76.xyz/enforce: \"true\"}."
    ;;
  *)
    echo "Review ./README.md for the full requirements and Kubernetes admission documentation links."
    ;;
esac

