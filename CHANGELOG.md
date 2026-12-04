# Changelog

All notable changes to `xenOs76/docker-images` are documented in this file.

## Unreleased

### Feat

- Import `image-policy-webhook` (`imagepolicy.k8s.io/v1alpha1` mTLS backend, Go stdlib-only, distroless) for `ghcr.io/xenos76/docker-images/image-policy-webhook`
- Import `validating-webhook` (`admission.k8s.io/v1` Pod & image policy service, Go, distroless) for `ghcr.io/xenos76/docker-images/validating-webhook`
- Separate `validating-webhook` Kubernetes deployment assets (`kustomize/` and `scripts/gen-certs.sh`) under `validating-webhook/deploy/` with `.dockerignore`
- Add Nix development shell (`flake.nix`, `nixos-26.11`) and `direnv` auto-loading (`.envrc`) with Go, `golangci-lint`, `govulncheck`, `hadolint`, `trivy`, `cosign`, `actionlint`, `markdownlint-cli2`, `kubectl`, `jq`, `openssl`, `python3`, and `shellcheck`
- Add `Makefile` targets for Go tests (`-race`), `golangci-lint`, Dockerfile linting (`hadolint` + `trivy config`), and local Docker builds

### Ci

- Add reusable PR/push CI workflow (`.github/workflows/_ci-image.yml`) running Go tests, `golangci-lint`, `govulncheck`, Hadolint, Trivy config/image scans with per-image SARIF upload, and multi-arch build verification
- Add reusable signed-tag release workflow (`.github/workflows/_release-image.yml`) enforcing signed annotated tags on `main` (`verify-tag`), multi-arch GHCR publishing (`linux/amd64`, `linux/arm64`), per-platform Trivy/SARIF scans, per-platform SPDX JSON SBOM generation, keyless Cosign OIDC signing and attestation, in-CI verification, and stable-only `:latest` re-tagging
- Add per-image caller workflows for `image-policy-webhook` and `validating-webhook` with all GitHub Actions pinned by commit SHA

### Docs

- Document CKS hands-on exercise purpose, GHCR image catalog, signed-tag release process, and immutable-digest Cosign verification in `README.md` (linking to `xenOs76/ansible/k8s-homelab`)
- Add `AGENTS.md` for AI agent operational guidance and an OKF v0.2 conformant `docs/` knowledge bundle (`docs/index.md`, `docs/log.md`, `docs/cks-exercises/`)
- Add standalone CKS-19 (`image-policy-webhook`) and CKS-31 (`validating-webhook`) exercise guides with `setup-challenge.sh`, `verify-challenge.sh`, `reset-challenge.sh`, and `hint.sh`

### Chore

- Import shared `golangci-lint` v2 configuration (`.golangci.yml`) and resolve all lint findings across both Go modules
- Add `.markdownlint.yaml`, `.markdownlintignore`, and `.gitignore`
