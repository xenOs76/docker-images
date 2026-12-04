# validating-webhook

Kubernetes `ValidatingWebhookConfiguration` (`admission.k8s.io/v1`) service written in Go 1.27.4, packaged as a distroless container image for `ghcr.io/xenos76/docker-images/validating-webhook`.

Built for CKS hands-on admission-control exercises — see [CKS-31: Dynamic `ValidatingWebhookConfiguration` for Pod & Image Policy](../docs/cks-exercises/cks-31-validating-webhook/README.md).

## Features

- Implements `POST /validate` for Kubernetes `admission.k8s.io/v1` `AdmissionReview` requests.
- Built-in configurable Pod policy (`internal/webhook/validator.go`):
  - `--required-labels` (`REQUIRED_LABELS`, default `app.kubernetes.io/name`): require non-empty Pod labels.
  - `--disallow-latest-tag` (`DISALLOW_LATEST_TAG`, default `true`): reject images using `:latest` or omitting an explicit tag/digest.
  - `--allowed-registries` (`ALLOWED_REGISTRIES`, default empty): optionally restrict container images to specific registry prefixes (e.g., `ghcr.io/xenos76`, `registry.k8s.io`).
  - `--audit-only` (`AUDIT_ONLY`, default `false`): allow Pods while logging `WARN` entries, returning `warnings`, and attaching `auditAnnotations["validating-webhook.os76.xyz/warning"]`.
- Hot-reloads TLS certificates (`--tls-cert-file`, `--tls-key-file`) on file change without restarting the pod.
- Exposes `GET /healthz` and `GET /readyz` over HTTPS (`:8443`).
- Structured JSON logs via `log/slog`.

## Local build & test

From the repository root:

```bash
make test-validating-webhook
make lint-validating-webhook
make build-validating-webhook
```

## Deploy with Kustomize

### Option A: With `cert-manager`

```bash
kubectl apply -k validating-webhook/deploy/kustomize/overlays/cert-manager
```

### Option B: Without `cert-manager` (self-signed CA helper)

```bash
kubectl apply -k validating-webhook/deploy/kustomize/base
./validating-webhook/deploy/scripts/gen-certs.sh --apply
```

> [!NOTE]
> `ValidatingWebhookConfiguration` defaults to `failurePolicy: Ignore` for safe initial rollout and excludes `kube-system`, `validating-webhook`, and namespaces labeled `admission.os76.xyz/ignore=true`. Switch `failurePolicy` to `Fail` once verified in-cluster.
