// Package webhook implements a Kubernetes ValidatingWebhookConfiguration
// (admission.k8s.io/v1) HTTP/TLS server, pluggable admission validators, and a
// hot-reloading TLS certificate provider.
//
// Typical usage wires a [CertReloader], a [Validator] (such as [PodValidator]),
// and a [Handler] into an [net/http.Server]:
//
//   - POST /validate evaluates admission.k8s.io/v1 AdmissionReview payloads.
//   - GET /healthz serves Kubernetes liveness probes.
//   - GET /readyz serves Kubernetes readiness probes backed by TLS cert state.
package webhook
