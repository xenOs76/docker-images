# syntax=docker/dockerfile:1
#
# Kubernetes ImagePolicyWebhook (imagepolicy.k8s.io/v1alpha1) backend
#
# Build:
#   make build-image-policy-webhook
#
ARG GO_VERSION=1.27.4

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build

ARG TARGETOS=linux
ARG TARGETARCH
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod ./
COPY cmd/ cmd/
COPY internal/ internal/

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/image-policy-webhook ./cmd/image-policy-webhook

FROM gcr.io/distroless/static-debian12:nonroot

ARG LABEL_CREATED
ARG LABEL_DESCRIPTION
ARG LABEL_REVISION
ARG LABEL_SOURCE

LABEL org.opencontainers.image.authors="xeno@os76.xyz"
LABEL org.opencontainers.image.created=$LABEL_CREATED
LABEL org.opencontainers.image.description=$LABEL_DESCRIPTION
LABEL org.opencontainers.image.revision=$LABEL_REVISION
LABEL org.opencontainers.image.source=$LABEL_SOURCE
LABEL org.opencontainers.image.title="image-policy-webhook"
LABEL org.opencontainers.image.url=$LABEL_SOURCE

COPY --from=build /out/image-policy-webhook /image-policy-webhook

USER 65532:65532

EXPOSE 8444 8081

ENTRYPOINT ["/image-policy-webhook"]

