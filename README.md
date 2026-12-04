# docker-images

Multi-architecture (`linux/amd64`, `linux/arm64`) container images built for **CKS (Certified Kubernetes Security Specialist)** hands-on admission-control exercises (Killercoda and open CKS labs).

Need a local `kubeadm` cluster to run these exercises? See the companion Kubernetes lab Ansible playbook: [xenOs76/ansible/k8s-homelab](https://github.com/xenOs76/ansible/tree/main/k8s-homelab).

## Published Images

| Image | GHCR Repository | Description | CKS Exercise |
| :--- | :--- | :--- | :--- |
| `image-policy-webhook` | `ghcr.io/xenos76/docker-images/image-policy-webhook` | Kubernetes `ImagePolicyWebhook` (`imagepolicy.k8s.io/v1alpha1`) mTLS backend (Go stdlib-only, distroless) | [CKS-19: Immutable Image Digests, Cosign & `ImagePolicyWebhook`](docs/cks-exercises/cks-19-image-policy-webhook/README.md) |
| `validating-webhook` | `ghcr.io/xenos76/docker-images/validating-webhook` | Kubernetes `ValidatingWebhookConfiguration` (`admission.k8s.io/v1`) Pod & image policy service (Go, distroless) | [CKS-31: Dynamic `ValidatingWebhookConfiguration`](docs/cks-exercises/cks-31-validating-webhook/README.md) |

All images are published to GitHub Container Registry (GHCR), scanned per architecture with Trivy, attested with per-architecture SPDX JSON SBOMs, and signed keyless with Sigstore Cosign OIDC.

## Documentation & Agent Knowledge Base

- **CKS Exercises (OKF v0.2 bundle):** Start at [docs/index.md](docs/index.md) or browse [docs/cks-exercises/index.md](docs/cks-exercises/index.md).
- **AI Agent Guide:** See [AGENTS.md](AGENTS.md) for repository layout, commands, how to add a new image, and release/security invariants.

## Verify Image Signature & SBOM

Resolve the tag to an immutable platform digest first, then verify both the keyless Cosign signature and the SPDX JSON SBOM attestation before pulling that exact digest:

```bash
IMAGE="image-policy-webhook"   # or "validating-webhook"
TAG="${TAG:-latest}"
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
REPO="ghcr.io/xenos76/docker-images/${IMAGE}"
DIGEST=$(docker buildx imagetools inspect "${REPO}:${TAG}" --raw \
  | jq -r --arg arch "$ARCH" '.manifests[] | select(.platform.os=="linux" and .platform.architecture==$arch) | .digest')
IMAGE_REF="${REPO}@${DIGEST}"
OIDC_IDENTITY_RE="^https://github\.com/xenOs76/docker-images/\.github/workflows/_release-image\.yml@refs/tags/${IMAGE}/v.*$"

cosign verify \
  --certificate-identity-regexp "${OIDC_IDENTITY_RE}" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com" \
  "${IMAGE_REF}"

cosign verify-attestation \
  --type spdxjson \
  --certificate-identity-regexp "${OIDC_IDENTITY_RE}" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com" \
  "${IMAGE_REF}"

docker pull "${IMAGE_REF}"
```

## Local Development

A Nix development shell (`flake.nix`) is provided with all required Go, Docker, Kubernetes, and linting tools and auto-loads via `direnv`:

```bash
direnv allow  # or: nix develop
make help
make test     # Run Go unit tests with -race for all Go images
make lint     # Run golangci-lint, hadolint, and trivy config checks
make build    # Build all Docker images locally
```

## Cutting a Release (Signed Tags Required)

Release workflows are triggered **only** by pushing a cryptographically signed annotated tag pointing to a commit on `main`:

```bash
git tag -s image-policy-webhook/v0.1.0 -m "Release image-policy-webhook v0.1.0"
git push origin image-policy-webhook/v0.1.0
```

Unsigned tags, lightweight tags, and tags not reachable from `main` are rejected by the `verify-tag` CI gate before any image is built, pushed, or signed.

## License

This project is licensed under the [MIT License](LICENSE).
