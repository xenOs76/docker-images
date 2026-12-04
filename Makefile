REGISTRY ?= ghcr.io/xenos76/docker-images
GO_VERSION ?= 1.27.4
# Not named GOPROXY: that collides with the Go toolchain env var in many shells.
GO_MODULE_PROXY ?= https://proxy.golang.org,direct

LABEL_SOURCE ?= https://github.com/xenOs76/docker-images
LABEL_CREATED ?= $(shell date -Iseconds 2>/dev/null)
LABEL_REVISION ?= $(shell git rev-parse HEAD 2>/dev/null)
GIT_SHA_SHORT := $(shell git rev-parse --short HEAD 2>/dev/null)
GIT_SHA_LONG := $(shell git rev-parse HEAD 2>/dev/null)

IMAGE_POLICY_WEBHOOK_IMAGE := $(REGISTRY)/image-policy-webhook
IMAGE_POLICY_WEBHOOK_DESCRIPTION ?= Kubernetes ImagePolicyWebhook (imagepolicy.k8s.io/v1alpha1) admission backend
IMAGE_POLICY_WEBHOOK_BUILD_ARGS = \
	--build-arg GO_VERSION=$(GO_VERSION) \
	--build-arg GOPROXY=$(GO_MODULE_PROXY) \
	--build-arg LABEL_SOURCE=$(LABEL_SOURCE) \
	--build-arg 'LABEL_DESCRIPTION=$(IMAGE_POLICY_WEBHOOK_DESCRIPTION)' \
	--build-arg LABEL_CREATED=$(LABEL_CREATED) \
	--build-arg LABEL_REVISION=$(LABEL_REVISION)
IMAGE_POLICY_WEBHOOK_TAGS = -t $(IMAGE_POLICY_WEBHOOK_IMAGE):latest
ifneq ($(GIT_SHA_SHORT),)
IMAGE_POLICY_WEBHOOK_TAGS += -t $(IMAGE_POLICY_WEBHOOK_IMAGE):$(GIT_SHA_SHORT)
endif
ifneq ($(GIT_SHA_LONG),)
IMAGE_POLICY_WEBHOOK_TAGS += -t $(IMAGE_POLICY_WEBHOOK_IMAGE):$(GIT_SHA_LONG)
endif

VALIDATING_WEBHOOK_IMAGE := $(REGISTRY)/validating-webhook
VALIDATING_WEBHOOK_DESCRIPTION ?= Kubernetes ValidatingWebhookConfiguration admission service
VALIDATING_WEBHOOK_BUILD_ARGS = \
	--build-arg GO_VERSION=$(GO_VERSION) \
	--build-arg GOPROXY=$(GO_MODULE_PROXY) \
	--build-arg LABEL_SOURCE=$(LABEL_SOURCE) \
	--build-arg 'LABEL_DESCRIPTION=$(VALIDATING_WEBHOOK_DESCRIPTION)' \
	--build-arg LABEL_CREATED=$(LABEL_CREATED) \
	--build-arg LABEL_REVISION=$(LABEL_REVISION)
VALIDATING_WEBHOOK_TAGS = -t $(VALIDATING_WEBHOOK_IMAGE):latest
ifneq ($(GIT_SHA_SHORT),)
VALIDATING_WEBHOOK_TAGS += -t $(VALIDATING_WEBHOOK_IMAGE):$(GIT_SHA_SHORT)
endif
ifneq ($(GIT_SHA_LONG),)
VALIDATING_WEBHOOK_TAGS += -t $(VALIDATING_WEBHOOK_IMAGE):$(GIT_SHA_LONG)
endif

.DEFAULT_GOAL := help

.PHONY: help test lint build \
	test-image-policy-webhook lint-image-policy-webhook lint-dockerfile-image-policy-webhook build-image-policy-webhook \
	test-validating-webhook lint-validating-webhook lint-dockerfile-validating-webhook build-validating-webhook

help: ## Show available targets
	@printf 'Usage: make <target>\n\nTargets:\n'
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-28s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

test: test-image-policy-webhook test-validating-webhook ## Run Go tests for all images

lint: lint-image-policy-webhook lint-validating-webhook ## Run Go and Dockerfile linters for all images

build: build-image-policy-webhook build-validating-webhook ## Build all Docker images locally

test-image-policy-webhook: ## Run image-policy-webhook Go tests with race detector
	cd image-policy-webhook && GOPROXY=$(GO_MODULE_PROXY) go test -race -count=1 ./...

lint-dockerfile-image-policy-webhook: ## Lint image-policy-webhook Dockerfile with hadolint and trivy
	hadolint --failure-threshold error image-policy-webhook/Dockerfile
	trivy config --severity HIGH,CRITICAL --exit-code 1 image-policy-webhook/Dockerfile

lint-image-policy-webhook: lint-dockerfile-image-policy-webhook ## Run golangci-lint and Dockerfile linters on image-policy-webhook
	cd image-policy-webhook && golangci-lint run --config=../.golangci.yml ./...

build-image-policy-webhook: ## Build image-policy-webhook Docker image
	docker build $(IMAGE_POLICY_WEBHOOK_BUILD_ARGS) $(IMAGE_POLICY_WEBHOOK_TAGS) -f image-policy-webhook/Dockerfile image-policy-webhook

test-validating-webhook: ## Run validating-webhook Go tests with race detector
	cd validating-webhook && GOPROXY=$(GO_MODULE_PROXY) go test -race -count=1 ./...

lint-dockerfile-validating-webhook: ## Lint validating-webhook Dockerfile with hadolint and trivy
	hadolint --failure-threshold error validating-webhook/Dockerfile
	trivy config --severity HIGH,CRITICAL --exit-code 1 validating-webhook/Dockerfile

lint-validating-webhook: lint-dockerfile-validating-webhook ## Run golangci-lint and Dockerfile linters on validating-webhook
	cd validating-webhook && golangci-lint run --config=../.golangci.yml ./...

build-validating-webhook: ## Build validating-webhook Docker image
	docker build $(VALIDATING_WEBHOOK_BUILD_ARGS) $(VALIDATING_WEBHOOK_TAGS) -f validating-webhook/Dockerfile validating-webhook

