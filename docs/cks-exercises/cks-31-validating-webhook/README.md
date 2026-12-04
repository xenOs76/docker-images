---
type: CKS Exercise
title: "CKS-31: Dynamic ValidatingWebhookConfiguration for Pod & Image Policy"
description: Configure a live HTTPS ValidatingWebhookConfiguration service to enforce Pod labels, non-latest image tags, and allowed registries without editing kube-apiserver.
resource: ghcr.io/xenos76/docker-images/validating-webhook
tags: [cks, supply-chain, validating-webhook, admission-control, kustomize]
status: stable
generated: { by: antigravity/gemini-4, at: 2026-12-04T23:20:00Z }
sources:
  - id: k8s-dynamic-admission
    resource: https://kubernetes.io/docs/reference/access-authn-authz/extensible-admission-controllers/
    title: Kubernetes Dynamic Admission Control
  - id: k8s-vwc-v1
    resource: https://kubernetes.io/docs/reference/kubernetes-api/extend-resources/validating-webhook-configuration-v1/
    title: ValidatingWebhookConfiguration v1 API Reference
  - id: k8s-homelab-ansible
    resource: https://github.com/xenOs76/ansible/tree/main/k8s-homelab
    title: xenOs76 Kubernetes Homelab Ansible Playbook
---

# CKS-31: Dynamic `ValidatingWebhookConfiguration` for Pod & Image Policy

## Purpose & Lab Environment

This exercise practices Kubernetes dynamic admission control for the **CKS (Certified Kubernetes Security Specialist)** exam using `ghcr.io/xenos76/docker-images/validating-webhook`. It can be run on any `kubeadm` cluster (for example, provisioned with the [k8s-homelab Ansible playbook](https://github.com/xenOs76/ansible/tree/main/k8s-homelab)[^k8s-homelab-ansible]).

## Permitted Documentation

- [Dynamic Admission Control (kubernetes.io)](https://kubernetes.io/docs/reference/access-authn-authz/extensible-admission-controllers/)[^k8s-dynamic-admission]
- [ValidatingWebhookConfiguration v1 API Reference (kubernetes.io)](https://kubernetes.io/docs/reference/kubernetes-api/extend-resources/validating-webhook-configuration-v1/)[^k8s-vwc-v1]

## Scenario Context

Run `./setup-challenge.sh` before starting.

1. Namespace `cks-vwc-system` runs a live HTTPS Go validating admission webhook (`Deployment` `validating-webhook` using `ghcr.io/xenos76/docker-images/validating-webhook:latest` with `--audit-only=true`, exposed by `Service` `validating-webhook` on port `443` -> `8443` at path `/validate`).
2. The webhook TLS Secret (`validating-webhook-tls`) is already mounted and healthy, and its CA certificate is staged locally at `./output/certs/ca.crt`.
3. Namespace `cks-vwc-app` is labeled `admission.os76.xyz/enforce=true` for testing live Pod admission enforcement.

## Exercise Requirements

1. **Harden the webhook policy on `Deployment` `validating-webhook` in namespace `cks-vwc-system`:**
   - Update the container `args` to enforce all three supply-chain rules:
     - `--required-labels=app.kubernetes.io/name,team`
     - `--disallow-latest-tag=true`
     - `--allowed-registries=ghcr.io/xenos76,registry.k8s.io`
   - Wait for `deploy/validating-webhook` to roll out and become `Ready`.
2. **Create a `ValidatingWebhookConfiguration` (`admissionregistration.k8s.io/v1`) named `cks-vwc-pod-policy.os76.xyz`:**[^k8s-vwc-v1]
   - Configure a webhook entry (`pods.validating-webhook.os76.xyz`) with:
     - `admissionReviewVersions: ["v1"]`
     - `sideEffects: None`
     - `timeoutSeconds: 5`
     - `failurePolicy: Fail`
   - Set `rules` to intercept `CREATE` and `UPDATE` operations on `pods` (`apiGroups: [""]`, `apiVersions: ["v1"]`, `scope: Namespaced`).
   - Set `clientConfig.service` to namespace `cks-vwc-system`, name `validating-webhook`, path `/validate`, port `443`.
   - Populate `clientConfig.caBundle` with the single-line base64-encoded CA certificate from `./output/certs/ca.crt`.
   - Set `namespaceSelector` to match `admission.os76.xyz/enforce: "true"` so `kube-system`, `cks-vwc-system`, and other cluster namespaces are never blocked.
3. **Verify live admission auditing (`--dry-run=server`):**
   - With `--audit-only=true`, confirm that Pods in `cks-vwc-app` violating required labels, using `:latest`/untagged images, or pulling from disallowed registries are admitted with a `Warning: audit-only:` message.
   - Confirm that a compliant Pod in `cks-vwc-app` (e.g., `registry.k8s.io/pause:3.10` with labels `app.kubernetes.io/name=demo` and `team=sec`) is admitted without warnings.

## Verification & Lifecycle

From `docs/cks-exercises/cks-31-validating-webhook/`:

```bash
./setup-challenge.sh
./hint.sh 1
./verify-challenge.sh
./reset-challenge.sh
```

## Exam Tips & Pitfalls

- **`caBundle` must be single-line base64:** Run `base64 -w0 < ./output/certs/ca.crt` (or `base64 < ./output/certs/ca.crt | tr -d '\n'`). Embedded newlines cause YAML/API validation errors or TLS handshake failures.
- **Preventing webhook deadlocks with `namespaceSelector`:** An omitted or empty `namespaceSelector: {}` matches every namespace.[^k8s-dynamic-admission] Combined with `failurePolicy: Fail`, that causes a cluster deadlock if the webhook Pods restart. Always use either opt-in (`matchLabels`) or opt-out (`matchExpressions` excluding `kube-system` and the webhook namespace).
- **`failurePolicy: Fail` vs `Ignore`:** Use `Ignore` only while staging; security enforcement requires `failurePolicy: Fail` so webhook outages fail closed.
- **Inspect structured logs:** `kubectl -n cks-vwc-system logs deploy/validating-webhook` emits JSON logs for every `AdmissionReview` decision.
- **Compare with static control-plane webhooks:** See [CKS-19: `ImagePolicyWebhook`](../cks-19-image-policy-webhook/README.md) for the static `kube-apiserver` admission plugin.

[^k8s-dynamic-admission]: Kubernetes Dynamic Admission Control
[^k8s-vwc-v1]: ValidatingWebhookConfiguration v1 API Reference
[^k8s-homelab-ansible]: xenOs76 Kubernetes Homelab Ansible Playbook
