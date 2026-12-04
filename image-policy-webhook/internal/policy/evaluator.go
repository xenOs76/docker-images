// Package policy evaluates Kubernetes ImagePolicyWebhook (imagepolicy.k8s.io/v1alpha1)
// ImageReview requests against configurable container image rules.
package policy

import (
	"fmt"
	"slices"
	"strings"
)

// Config controls how container images in an ImageReview are validated.
type Config struct {
	// RequireDigest rejects images that do not pin an immutable @sha256:<64-hex> digest.
	RequireDigest bool
	// DisallowLatestTag rejects images using ":latest" or omitting an explicit tag/digest.
	DisallowLatestTag bool
	// AllowedRegistries restricts images to matching registry prefixes when non-empty.
	AllowedRegistries []string
	// DeniedSubstrings rejects any image containing one of these case-insensitive substrings.
	DeniedSubstrings []string
	// ExemptNamespaces automatically allows ImageReview requests from these namespaces.
	ExemptNamespaces []string
	// AuditOnly logs and annotates violations while still returning Allowed=true.
	AuditOnly bool
}

// Result is the outcome of evaluating an ImageReview.
type Result struct {
	Allowed          bool
	Reason           string
	AuditAnnotations map[string]string
	Exempt           bool
	Violations       []string
}

// Evaluator applies a Config to incoming ImageReview specs.
type Evaluator struct {
	cfg Config
}

// NewEvaluator constructs an Evaluator from cfg.
func NewEvaluator(cfg Config) *Evaluator {
	return &Evaluator{cfg: cfg}
}

// Evaluate checks all container images for the given namespace.
func (e *Evaluator) Evaluate(namespace string, images []string) Result {
	if namespace != "" && slices.Contains(e.cfg.ExemptNamespaces, namespace) {
		return Result{
			Allowed: true,
			Exempt:  true,
		}
	}

	var violations []string

	for _, img := range images {
		trimmed := strings.TrimSpace(img)
		if trimmed == "" {
			violations = append(violations, "empty container image reference")
			continue
		}

		if reason := e.checkImage(trimmed); reason != "" {
			violations = append(violations, fmt.Sprintf("%q: %s", trimmed, reason))
		}
	}

	if len(violations) == 0 {
		return Result{Allowed: true}
	}

	joined := strings.Join(violations, "; ")
	if e.cfg.AuditOnly {
		return Result{
			Allowed: true,
			AuditAnnotations: map[string]string{
				"image-policy.os76.xyz/warning": joined,
			},
			Violations: violations,
		}
	}

	return Result{
		Allowed: false,
		Reason:  joined,
		AuditAnnotations: map[string]string{
			"image-policy.os76.xyz/denied": joined,
		},
		Violations: violations,
	}
}

func (e *Evaluator) checkImage(image string) string {
	lower := strings.ToLower(image)
	for _, sub := range e.cfg.DeniedSubstrings {
		if sub != "" && strings.Contains(lower, strings.ToLower(sub)) {
			return fmt.Sprintf("matches denied substring %q", sub)
		}
	}

	if len(e.cfg.AllowedRegistries) > 0 && !matchesAllowedRegistry(image, e.cfg.AllowedRegistries) {
		return fmt.Sprintf("registry not in allowed list %v", e.cfg.AllowedRegistries)
	}

	hasDigest := hasValidSHA256Digest(image)
	if e.cfg.RequireDigest && !hasDigest {
		return "image must be pinned to an immutable @sha256:<64-hex> digest"
	}

	if e.cfg.DisallowLatestTag && !hasDigest {
		tag := extractTag(image)
		if tag == "" || strings.EqualFold(tag, "latest") {
			return "mutable :latest or untagged image is not allowed"
		}
	}

	return ""
}

func hasValidSHA256Digest(image string) bool {
	_, digest, ok := strings.Cut(image, "@sha256:")
	if !ok || len(digest) != 64 {
		return false
	}

	for i := range len(digest) {
		c := digest[i]

		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}

	return true
}

func extractTag(image string) string {
	// Strip digest if present (already handled by caller, defensive).
	ref, _, _ := strings.Cut(image, "@")
	lastSlash := strings.LastIndex(ref, "/")

	lastColon := strings.LastIndex(ref, ":")
	if lastColon > lastSlash {
		return ref[lastColon+1:]
	}

	return ""
}

func matchesAllowedRegistry(image string, allowed []string) bool {
	for _, prefix := range allowed {
		p := strings.TrimRight(strings.TrimSpace(prefix), "/")
		if p == "" {
			continue
		}

		if strings.HasPrefix(image, p+"/") {
			return true
		}
	}

	return false
}
