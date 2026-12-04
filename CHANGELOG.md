# Changelog

All notable changes to `xenOs76/docker-images` are documented in this file.

## image-policy-webhook/v0.1.0 (2026-12-05)

### Feat

- Import `image-policy-webhook` (`imagepolicy.k8s.io/v1alpha1` mTLS backend, Go stdlib-only, distroless) for `ghcr.io/xenos76/docker-images/image-policy-webhook`
- Add Nix development shell (`flake.nix`, `nixos-26.11`), `direnv` auto-loading (`.envrc`), and `Makefile` targets for Go tests (`-race`), `golangci-lint`, Dockerfile linting (`hadolint` + `trivy config`), and local Docker builds

### Ci

- Add reusable PR/push CI workflow (`.github/workflows/_ci-image.yml`) and signed-tag release workflow (`.github/workflows/_release-image.yml`) with multi-arch GHCR publishing (`linux/amd64`, `linux/arm64`), per-platform Trivy scans, per-platform SPDX JSON SBOMs, and keyless Cosign OIDC signing/attestation
- Add `ci-image-policy-webhook.yml` and `release-image-policy-webhook.yml` with all GitHub Actions pinned by commit SHA

### Docs

- Document CKS hands-on exercise purpose, GHCR image catalog, signed-tag release process, and immutable-digest Cosign verification in `README.md` (linking to `xenOs76/ansible/k8s-homelab`)
- Add `AGENTS.md` and an OKF v0.2 conformant `docs/` knowledge bundle with the standalone CKS-19 exercise guide and lifecycle scripts

### Chore

- Import shared `golangci-lint` v2 configuration (`.golangci.yml`) and resolve all lint findings
- Add `.markdownlint.yaml`, `.markdownlintignore`, and `.gitignore`

## validating-webhook/v0.1.0 (2026-12-05)

### Feat

- Import `validating-webhook` (`admission.k8s.io/v1` Pod & image policy service, Go, distroless) for `ghcr.io/xenos76/docker-images/validating-webhook`
- Separate Kubernetes deployment assets (`kustomize/` and `scripts/gen-certs.sh`) under `validating-webhook/deploy/` with `.dockerignore`

### Fix

- Upgrade `golang.org/x/net` (`v0.60.0` -> `v0.63.0`, resolving `CVE-2026-78661` / `GO-2026-6866` / `GO-2026-6860`) and update all Go module dependencies to latest

### Ci

- Add `ci-validating-webhook.yml` and `release-validating-webhook.yml` invoking the reusable CI and signed-tag Cosign release workflows with all GitHub Actions pinned by commit SHA

### Docs

- Add standalone CKS-31 (`validating-webhook`) exercise guide and lifecycle scripts (`setup-challenge.sh`, `verify-challenge.sh`, `reset-challenge.sh`, `hint.sh`) in `docs/cks-exercises/cks-31-validating-webhook/`

### Chore

- Resolve all `golangci-lint` v2 findings across `validating-webhook`
