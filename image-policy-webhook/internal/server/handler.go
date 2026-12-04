// Package server implements the HTTPS HTTP handler and TLS lifecycle for
// Kubernetes ImagePolicyWebhook (imagepolicy.k8s.io/v1alpha1) ImageReview.
package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/xenOs76/docker-images/image-policy-webhook/internal/policy"
)

const (
	imagePolicyAPIVersion = "imagepolicy.k8s.io/v1alpha1"
	imageReviewKind       = "ImageReview"
	maxBodyBytes          = 1 << 20 // 1 MiB
)

// ImageReview mirrors Kubernetes imagepolicy.k8s.io/v1alpha1 ImageReview.
type ImageReview struct {
	APIVersion string            `json:"apiVersion"`
	Kind       string            `json:"kind"`
	Spec       ImageReviewSpec   `json:"spec"`
	Status     ImageReviewStatus `json:"status"`
}

// ImageReviewSpec is the request payload sent by kube-apiserver.
type ImageReviewSpec struct {
	Containers  []ImageReviewContainerSpec `json:"containers,omitempty"`
	Annotations map[string]string          `json:"annotations,omitempty"`
	Namespace   string                     `json:"namespace,omitempty"`
}

// ImageReviewContainerSpec describes a single container image under review.
type ImageReviewContainerSpec struct {
	Image string `json:"image,omitempty"`
}

// ImageReviewStatus is the decision returned to kube-apiserver.
type ImageReviewStatus struct {
	Allowed          bool              `json:"allowed"`
	Reason           string            `json:"reason,omitempty"`
	AuditAnnotations map[string]string `json:"auditAnnotations,omitempty"`
}

// Handler serves ImageReview, liveness, and readiness endpoints.
type Handler struct {
	eval   *policy.Evaluator
	logger *slog.Logger
	ready  func() bool
}

// NewHandler constructs a Handler.
func NewHandler(eval *policy.Evaluator, logger *slog.Logger, ready func() bool) *Handler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}

	if ready == nil {
		ready = func() bool { return true }
	}

	return &Handler{
		eval:   eval,
		logger: logger,
		ready:  ready,
	}
}

// Routes registers the HTTP endpoints on a new ServeMux.
func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /image-review", h.handleImageReview)
	mux.HandleFunc("POST /validate", h.handleImageReview)
	mux.HandleFunc("GET /healthz", h.handleHealthz)
	mux.HandleFunc("GET /readyz", h.handleReadyz)

	return mux
}

// HealthRoutes registers only the liveness and readiness probe endpoints on a
// dedicated ServeMux suitable for an unauthenticated loopback HTTP listener
// when the main HTTPS listener enforces mTLS.
func (h *Handler) HealthRoutes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealthz)
	mux.HandleFunc("GET /readyz", h.handleReadyz)

	return mux
}

func (*Handler) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func (h *Handler) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	if !h.ready() {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func (h *Handler) handleImageReview(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		h.logger.Error("failed reading request body", "err", err)
		http.Error(w, "failed reading body", http.StatusBadRequest)

		return
	}

	if len(body) > maxBodyBytes {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}

	var req ImageReview
	if err := json.Unmarshal(body, &req); err != nil {
		h.logger.Warn("invalid ImageReview JSON", "err", err)
		http.Error(w, "invalid JSON", http.StatusBadRequest)

		return
	}

	if req.Kind != "" && req.Kind != imageReviewKind {
		http.Error(w, "unsupported kind", http.StatusBadRequest)
		return
	}

	images := make([]string, 0, len(req.Spec.Containers))
	for _, c := range req.Spec.Containers {
		images = append(images, c.Image)
	}

	res := h.eval.Evaluate(req.Spec.Namespace, images)

	resp := ImageReview{
		APIVersion: req.APIVersion,
		Kind:       imageReviewKind,
		Status: ImageReviewStatus{
			Allowed:          res.Allowed,
			Reason:           res.Reason,
			AuditAnnotations: res.AuditAnnotations,
		},
	}
	if resp.APIVersion == "" {
		resp.APIVersion = imagePolicyAPIVersion
	}

	if !res.Allowed || len(res.Violations) > 0 {
		h.logger.Warn("image review decision",
			"namespace", req.Spec.Namespace,
			"images", images,
			"allowed", res.Allowed,
			"reason", res.Reason,
			"violations", res.Violations,
		)
	} else {
		h.logger.Info("image review decision",
			"namespace", req.Spec.Namespace,
			"images", images,
			"allowed", res.Allowed,
			"exempt", res.Exempt,
		)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(resp); err != nil {
		h.logger.Error("failed encoding ImageReview response", "err", err)
	}
}
