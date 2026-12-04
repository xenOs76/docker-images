# AGENTS.md

Operational guide for AI coding and research agents working in `xenOs76/docker-images`.

## Repository Purpose

This repository builds and publishes multi-architecture (`linux/amd64`, `linux/arm64`) container images to GHCR (`ghcr.io/xenos76/docker-images/<image>`) for CKS (Certified Kubernetes Security Specialist) hands-on exercises (Killercoda and open CKS labs).

Companion Kubernetes lab provisioning playbook: [xenOs76/ansible/k8s-homelab](https://github.com/xenOs76/ansible/tree/main/k8s-homelab).

## Repository Layout

```text
docker-images/
├── .github/workflows/
│   ├── _ci-image.yml              # Reusable PR/push CI workflow
│   ├── _release-image.yml         # Reusable signed-tag release + Cosign workflow
│   ├── image-policy-webhook.yml   # Per-image caller workflow
│   └── validating-webhook.yml     # Per-image caller workflow
├── .golangci.yml                  # Shared golangci-lint v2 config for all Go modules
├── .markdownlint.yaml             # Shared markdownlint config
├── Makefile                       # Local test, lint, and build targets
├── docs/                          # OKF v0.2 conformant knowledge bundle (start at docs/index.md)
├── image-policy-webhook/          # Go module + distroless Dockerfile
└── validating-webhook/            # Go module + distroless Dockerfile + deploy/ (kustomize, scripts)
```

## Knowledge Discovery (Progressive Disclosure)

The `docs/` directory is an **Open Knowledge Format (OKF) v0.2** bundle.

1. Read [docs/index.md](docs/index.md) first to discover top-level sections.
2. Read [docs/cks-exercises/index.md](docs/cks-exercises/index.md) to pick only the exercise relevant to the current task.
3. Inspect YAML frontmatter (`type`, `title`, `description`, `tags`, `sources`) before loading full bodies when triaging.

## Common Commands

```bash
make test                          # Go unit tests (-race) across all Go images
make lint                          # golangci-lint (v2) + hadolint + trivy config across all images
make build                         # Local docker build for all images
make test-image-policy-webhook     # Single-image Go tests
make lint-image-policy-webhook     # Single-image Go + Dockerfile linters
make test-validating-webhook       # Single-image Go tests
make lint-validating-webhook       # Single-image Go + Dockerfile linters
```

## Adding a New Image

1. Create `<image>/Dockerfile` (multi-stage, non-root, OCI labels `LABEL_CREATED`, `LABEL_DESCRIPTION`, `LABEL_REVISION`, `LABEL_SOURCE`) and `<image>/README.md`.
2. If Go-based, use module path `github.com/xenOs76/docker-images/<image>` and default `ARG GOPROXY=https://proxy.golang.org,direct`.
3. Add `test-<image>`, `lint-<image>`, and `build-<image>` targets to `Makefile`.
4. Add a thin caller workflow `.github/workflows/<image>.yml` invoking `_ci-image.yml` (on PR/push to `<image>/**`) and `_release-image.yml` (on signed tags `<image>/v*.*.*`).
5. Add the image to the table in `README.md` and any companion CKS exercise doc to `docs/cks-exercises/` (updating `docs/cks-exercises/index.md` and `docs/log.md`).

## Security & Release Invariants

- **Never commit secrets or private keys** (`certs/`, `*.key`, `*.pem` are gitignored).
- **Never commit private homelab hostnames** (`git.priv.os76.xyz`, `goproxy.0.os76.xyz`, `registry.0.os76.xyz`).
- **Signed tags only:** Releases are triggered exclusively by signed annotated tags `<image>/vX.Y.Z` on `main`. Do not add `workflow_dispatch` to `_release-image.yml`.
- **Pin all GitHub Actions by full commit SHA** with a trailing version comment (e.g., `# v6.1.0`).
- **Scope SARIF categories and BuildKit caches per image** (`trivy-<image>-amd64`, `trivy-<image>-arm64`, `scope=<image>`).
- **Cosign keyless OIDC:** Sign the OCI index and both platform manifests (`amd64`, `arm64`), attest both per-arch SPDX JSON SBOMs, and verify all signatures and attestations in CI.
