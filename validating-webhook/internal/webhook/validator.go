package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
)

// AuditWarningAnnotationKey is the Kubernetes AuditAnnotation key attached when
// PodPolicyConfig.AuditOnly allows a Pod despite policy violations.
const AuditWarningAnnotationKey = "validating-webhook.os76.xyz/warning"

// Result represents the outcome of validating a single AdmissionRequest.
type Result struct {
	// Allowed reports whether the admission request is permitted.
	Allowed bool
	// Message explains why a request was denied (or warned in audit-only mode).
	Message string
	// Warnings contains optional advisory messages surfaced by kubectl.
	Warnings []string
	// AuditAnnotations contains optional key/value pairs recorded in Kubernetes audit logs.
	AuditAnnotations map[string]string
}

// Validator evaluates a Kubernetes AdmissionRequest and returns an admission
// [Result]. Returning a non-nil error indicates an internal failure rather than
// a policy denial and causes the handler to reject the request with HTTP 500
// in AdmissionResponse.Result.
type Validator interface {
	Validate(ctx context.Context, req *admissionv1.AdmissionRequest) (Result, error)
}

// ValidatorFunc adapts an ordinary function to the [Validator] interface.
type ValidatorFunc func(ctx context.Context, req *admissionv1.AdmissionRequest) (Result, error)

// Validate invokes f(ctx, req).
func (f ValidatorFunc) Validate(ctx context.Context, req *admissionv1.AdmissionRequest) (Result, error) {
	return f(ctx, req)
}

// PodPolicyConfig controls the built-in Pod validation rules.
type PodPolicyConfig struct {
	// RequiredLabels lists label keys that must be present and non-empty on Pod metadata.
	RequiredLabels []string
	// DisallowLatestTag rejects container images using the ":latest" tag or omitting an explicit tag/digest.
	DisallowLatestTag bool
	// AllowedRegistries, when non-empty, requires every container image to start with one of these prefixes
	// (for example, "registry.example.com/").
	AllowedRegistries []string
	// AuditOnly, when true, allows Pods even when violations are found, logging
	// warnings and attaching AuditWarningAnnotationKey to AdmissionResponse.AuditAnnotations.
	AuditOnly bool
}

// PodValidator enforces PodPolicyConfig on core/v1 Pod CREATE and UPDATE requests.
type PodValidator struct {
	cfg PodPolicyConfig
}

// NewPodValidator creates a PodValidator with the given policy configuration.
func NewPodValidator(cfg PodPolicyConfig) *PodValidator {
	return &PodValidator{cfg: cfg}
}

// Validate checks core/v1 Pod CREATE and UPDATE admission requests against the
// configured [PodPolicyConfig]. Non-Pod resources and other operations (such as
// DELETE) are allowed unconditionally. All policy violations found on the Pod
// are aggregated into a single semicolon-separated denial message.
func (v *PodValidator) Validate(_ context.Context, req *admissionv1.AdmissionRequest) (Result, error) {
	if req.Kind.Group != "" || req.Kind.Kind != "Pod" {
		return Result{Allowed: true}, nil
	}

	if req.Operation != admissionv1.Create && req.Operation != admissionv1.Update {
		return Result{Allowed: true}, nil
	}

	var pod corev1.Pod
	if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
		return Result{}, fmt.Errorf("unmarshal pod object: %w", err)
	}

	var violations []string

	for _, key := range v.cfg.RequiredLabels {
		if strings.TrimSpace(pod.Labels[key]) == "" {
			violations = append(violations, fmt.Sprintf("missing required label %q", key))
		}
	}

	for _, c := range pod.Spec.InitContainers {
		violations = append(violations, v.checkImage("initContainer", c.Name, c.Image)...)
	}

	for _, c := range pod.Spec.Containers {
		violations = append(violations, v.checkImage("container", c.Name, c.Image)...)
	}

	for _, c := range pod.Spec.EphemeralContainers {
		violations = append(violations, v.checkImage("ephemeralContainer", c.Name, c.Image)...)
	}

	if len(violations) > 0 {
		msg := strings.Join(violations, "; ")
		if v.cfg.AuditOnly {
			return Result{
				Allowed:  true,
				Message:  msg,
				Warnings: []string{"audit-only: " + msg},
				AuditAnnotations: map[string]string{
					AuditWarningAnnotationKey: msg,
				},
			}, nil
		}

		return Result{
			Allowed: false,
			Message: msg,
		}, nil
	}

	return Result{Allowed: true}, nil
}

// checkImage validates a single container image reference against the tag and
// allowed-registry rules in v.cfg and returns any violation messages.
func (v *PodValidator) checkImage(kind, name, image string) []string {
	var violations []string

	if v.cfg.DisallowLatestTag && usesImplicitOrLatestTag(image) {
		msg := fmt.Sprintf("%s %q image %q must use an explicit non-latest tag or digest", kind, name, image)
		violations = append(violations, msg)
	}

	if len(v.cfg.AllowedRegistries) > 0 && !matchesAllowedRegistry(image, v.cfg.AllowedRegistries) {
		msg := fmt.Sprintf("%s %q image %q is not from an allowed registry", kind, name, image)
		violations = append(violations, msg)
	}

	return violations
}

// usesImplicitOrLatestTag reports whether image lacks both a digest and an
// explicit non-"latest" tag.
func usesImplicitOrLatestTag(image string) bool {
	if image == "" {
		return true
	}
	// Digest-pinned images (e.g. registry.example.com/org/app@sha256:...) are immutable.
	if strings.Contains(image, "@") {
		return false
	}
	// Only inspect the last path component so registry ports (host:5000/repo) are not treated as tags.
	_, lastSegment, hasSlash := strings.CutLast(image, "/")
	if !hasSlash {
		lastSegment = image
	}

	_, tag, hasTag := strings.CutLast(lastSegment, ":")
	if !hasTag {
		return true
	}

	return tag == "" || tag == "latest"
}

// matchesAllowedRegistry reports whether image starts with any non-empty
// registry prefix in allowed (normalizing each prefix to end with "/").
func matchesAllowedRegistry(image string, allowed []string) bool {
	for _, prefix := range allowed {
		if prefix == "" {
			continue
		}

		if !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}

		if strings.HasPrefix(image, prefix) {
			return true
		}
	}

	return false
}
