# image-policy-webhook

Kubernetes `ImagePolicyWebhook` (`imagepolicy.k8s.io/v1alpha1` `ImageReview`) backend written in Go (stdlib-only), packaged as a distroless container image for `ghcr.io/xenos76/docker-images/image-policy-webhook`.

Built for CKS hands-on admission-control exercises — see [CKS-19: Immutable Image Digests, Cosign Verification & `ImagePolicyWebhook`](../docs/cks-exercises/cks-19-image-policy-webhook/README.md).

## Features

- Implements `POST /image-review` (and `/validate` alias) for Kubernetes `imagepolicy.k8s.io/v1alpha1` `ImageReview` requests.
- Configurable policy flags (with environment-variable fallbacks):
  - `-addr` / `WEBHOOK_ADDR` (default `127.0.0.1:8444`)
  - `-health-addr` / `HEALTH_ADDR` (default `127.0.0.1:8081`, empty to disable): plain HTTP loopback listener exposing only `GET /healthz` and `GET /readyz` for kubelet probes when mTLS is enabled on `-addr`
  - `-tls-cert-file` / `TLS_CERT_FILE`, `-tls-key-file` / `TLS_KEY_FILE` (hot-reloaded on change)
  - `-tls-client-ca-file` / `TLS_CLIENT_CA_FILE` (optional mTLS verification of `kube-apiserver` client certificates)
  - `-require-digest` / `REQUIRE_DIGEST` (default `false`): require `@sha256:<64-hex>` digest on every container image
  - `-disallow-latest-tag` / `DISALLOW_LATEST_TAG` (default `true`): reject `:latest` or untagged images
  - `-allowed-registries` / `ALLOWED_REGISTRIES`: comma-separated allowed registry prefixes
  - `-denied-substrings` / `DENIED_SUBSTRINGS`: comma-separated case-insensitive denied substrings (e.g., `blocked-image`)
  - `-exempt-namespaces` / `EXEMPT_NAMESPACES` (default `kube-system`)
  - `-audit-only` / `AUDIT_ONLY` (default `false`): allow pods while logging `WARN` entries and attaching `status.auditAnnotations["image-policy.os76.xyz/warning"]`
- Exposes `GET /healthz` and `GET /readyz` over HTTPS.
- Designed to run as a control-plane **static Pod** (`hostNetwork: true`) so `kube-apiserver` with `defaultAllow: false` never hits a bootstrap deadlock.

## Local Build & Test

From the repository root:

```bash
make test-image-policy-webhook
make lint-image-policy-webhook
make build-image-policy-webhook
```
