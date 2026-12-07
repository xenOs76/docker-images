---
type: CKS Exercise
title: "CKS-19: Immutable Image Digests, Cosign Verification & ImagePolicyWebhook"
description: Pin container images to immutable @sha256 digests, verify images with Cosign, and configure a fail-closed ImagePolicyWebhook admission controller on kube-apiserver.
resource: ghcr.io/xenos76/docker-images/image-policy-webhook
tags: [cks, supply-chain, image-policy-webhook, cosign, admission-control]
status: stable
generated: { by: antigravity/gemini-4, at: 2026-12-04T23:20:00Z }
sources:
  - id: k8s-image-policy-webhook
    resource: https://kubernetes.io/docs/reference/access-authn-authz/admission-controllers/#imagepolicywebhook
    title: Kubernetes Admission Controllers — ImagePolicyWebhook
  - id: sigstore-cosign-verify
    resource: https://docs.sigstore.dev/cosign/verifying/verify/
    title: Sigstore Cosign Verification Documentation
  - id: k8s-homelab-ansible
    resource: https://github.com/xenOs76/ansible/tree/main/k8s-homelab
    title: xenOs76 Kubernetes Homelab Ansible Playbook
---

# CKS-19: Immutable Image Digests, Cosign Verification & `ImagePolicyWebhook`

## Purpose & Lab Environment

This exercise practices supply-chain hardening for the **CKS (Certified Kubernetes Security Specialist)** exam using the `ghcr.io/xenos76/docker-images/image-policy-webhook` backend image. It can be run on any `kubeadm` cluster (for example, provisioned with the [k8s-homelab Ansible playbook](https://github.com/xenOs76/ansible/tree/main/k8s-homelab)[^k8s-homelab-ansible]).

## Permitted Documentation

- [ImagePolicyWebhook (kubernetes.io)](https://kubernetes.io/docs/reference/access-authn-authz/admission-controllers/#imagepolicywebhook)[^k8s-image-policy-webhook]
- [Sigstore Cosign](https://docs.sigstore.dev/cosign/verifying/verify/)[^sigstore-cosign-verify]

## Scenario Context

Run `./setup-challenge.sh` on the control-plane node before starting (uses `sudo` if not run as `root`; override `WEBHOOK_IMAGE` to use a pinned tag or local mirror instead of the default `ghcr.io/xenos76/docker-images/image-policy-webhook:latest`).

1. The `image-policy-webhook` control-plane static Pod is installed at `/etc/kubernetes/manifests/image-policy-webhook.yaml` (listening on `127.0.0.1:8444` with mTLS and `127.0.0.1:8081` for health probes, enforcing `-require-digest=true`, `-disallow-latest-tag=true`, and `-audit-only=false` outside `kube-system`). If mTLS certificates in `/etc/kubernetes/admission/certs` or `/etc/kubernetes/admission/webhook-kubeconfig.yaml` are not already present, `./setup-challenge.sh` generates them automatically and waits for the static Pod in `kube-system` to become `Ready`.
2. Staged admission configuration files are created in `./output/admission/` (`kube-apiserver.yaml`, an initially insecure `defaultAllow: true` `admission-config.yaml`, and a reference copy of `image-policy-webhook.yaml`).
3. Namespace `cks-supply` runs Deployment `digest-app` using a mutable image tag (`nginx:1.31.9-alpine-perl`).

## Exercise Requirements

1. **Pin `digest-app` to an immutable digest:** Update Deployment `digest-app` in namespace `cks-supply` so its container image is pinned with `@sha256:<64-hex>` (resolved from the registry or live pulled image).
2. **Harden `AdmissionConfiguration` to fail-closed:** Update `./output/admission/admission-config.yaml` (`apiVersion: apiserver.config.k8s.io/v1`, `kind: AdmissionConfiguration`, plugin `ImagePolicyWebhook`) so that:
   - `defaultAllow: false`
   - `allowTTL: 50`
   - `denyTTL: 50`
   - `kubeConfigFile: /etc/kubernetes/admission/webhook-kubeconfig.yaml`
3. **Enable `ImagePolicyWebhook` on `kube-apiserver`:** Update `./output/admission/kube-apiserver.yaml` to:
   - Append `ImagePolicyWebhook` to `--enable-admission-plugins` (preserving `NodeRestriction`).
   - Add `--admission-control-config-file=/etc/kubernetes/admission/admission-config.yaml`.
4. **Document Cosign verification:** Write the `cosign verify` command (using `--key cosign.pub` or keyless `--certificate-identity-regexp` + `--certificate-oidc-issuer`) into `./output/cosign-verify.txt`.[^sigstore-cosign-verify]

## Verification & Lifecycle

From `docs/cks-exercises/cks-19-image-policy-webhook/`:

```bash
./setup-challenge.sh
./hint.sh 1
./verify-challenge.sh
./reset-challenge.sh
```

## Exam Tips & Pitfalls

- **Always back up `/etc/kubernetes/manifests/kube-apiserver.yaml` outside `/etc/kubernetes/manifests/`** (e.g., `/root/kube-apiserver.yaml.bak`) before editing on a live control plane; leaving a backup inside the manifests directory causes kubelet to attempt starting a second API server static Pod.
- **Wrap `imagePolicy:` inside `AdmissionConfiguration`:** Do not place bare `imagePolicy:` keys at the root of `admission-config.yaml`.[^k8s-image-policy-webhook]
- **Mount `/etc/kubernetes/admission` in `kube-apiserver.yaml`:** On a live cluster, passing `--admission-control-config-file` without a matching `hostPath` volume and `volumeMount` prevents `kube-apiserver` from starting.
- **Preserve `NodeRestriction`:** `NodeRestriction` is disabled by default in `kube-apiserver` itself (`kubeadm` enables it explicitly). Always append `,ImagePolicyWebhook` to `--enable-admission-plugins=NodeRestriction` rather than replacing it.
- **Bootstrap deadlock & DNS pitfalls:** Running `image-policy-webhook` as a control-plane static Pod (`hostNetwork: true`, `127.0.0.1:8444`) avoids both a CoreDNS bootstrap deadlock and the `hostNetwork` DNS gotcha (`kube-apiserver` uses the node's `/etc/hosts` snapshot at pod start rather than CoreDNS, so in-cluster `.svc` webhook URLs fail to resolve unless mapped in `/etc/hosts` before `kube-apiserver` starts).
- **Compare with dynamic webhooks:** See [CKS-31: Dynamic `ValidatingWebhookConfiguration`](../cks-31-validating-webhook/README.md) for an admission webhook that requires no `kube-apiserver` static Pod edits.

[^k8s-image-policy-webhook]: Kubernetes Admission Controllers — ImagePolicyWebhook
[^sigstore-cosign-verify]: Sigstore Cosign Verification Documentation
[^k8s-homelab-ansible]: xenOs76 Kubernetes Homelab Ansible Playbook
