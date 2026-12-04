package webhook

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	admissionv1 "k8s.io/api/admission/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// defaultMaxBodyBytes caps incoming AdmissionReview payloads at 1 MiB to
// prevent unbounded memory allocation on malformed or abusive requests.
const defaultMaxBodyBytes int64 = 1 << 20

// Handler serves Kubernetes ValidatingWebhookConfiguration AdmissionReview
// requests as well as /healthz and /readyz probes.
type Handler struct {
	validator    Validator
	logger       *slog.Logger
	ready        func() bool
	maxBodyBytes int64
}

// NewHandler constructs a [Handler] backed by validator. If logger is nil,
// [slog.Default] is used. If ready is nil, /readyz always reports HTTP 200 OK.
func NewHandler(validator Validator, logger *slog.Logger, ready func() bool) *Handler {
	if logger == nil {
		logger = slog.Default()
	}

	if ready == nil {
		ready = func() bool { return true }
	}

	return &Handler{
		validator:    validator,
		logger:       logger,
		ready:        ready,
		maxBodyBytes: defaultMaxBodyBytes,
	}
}

// Routes returns an [http.Handler] wired with method-aware ServeMux routes:
//   - POST /validate: evaluates Kubernetes admission.k8s.io/v1 AdmissionReview requests.
//   - GET /healthz: liveness probe endpoint.
//   - GET /readyz: readiness probe endpoint.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /validate", h.handleValidate)
	mux.HandleFunc("GET /healthz", h.handleHealthz)
	mux.HandleFunc("GET /readyz", h.handleReadyz)

	return mux
}

// handleHealthz responds with HTTP 200 OK for Kubernetes liveness probes.
func (*Handler) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok\n")
}

// handleReadyz serves Kubernetes readiness probes on GET /readyz.
//
// Readiness is determined by invoking the h.ready callback supplied to
// [NewHandler] (which defaults to always returning true when nil). In the
// webhook server (cmd/webhook/main.go), h.ready is wired to
// [CertReloader.Ready], which checks under a read lock that a valid TLS
// certificate/key pair has been loaded into memory.
//
// Responds with HTTP 200 OK ("ok\n") when ready, or HTTP 503 Service
// Unavailable ("not ready") otherwise.
func (h *Handler) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	if !h.ready() {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok\n")
}

// handleValidate enforces Content-Type and body size limits, decodes an
// admission.k8s.io/v1 AdmissionReview, invokes h.validator, logs the structured
// decision, and writes an AdmissionReview response echoing the request UID.
//
// Per the Kubernetes admission webhook contract, valid AdmissionReview requests
// always receive HTTP 200 OK even when Allowed is false (denials are conveyed
// via Response.Result with Code 403). Protocol errors return 400, 413, or 415.
func (h *Handler) handleValidate(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.maxBodyBytes)

	body, err := io.ReadAll(r.Body)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}

		http.Error(w, "failed to read request body", http.StatusBadRequest)

		return
	}

	var review admissionv1.AdmissionReview
	if err := json.Unmarshal(body, &review); err != nil {
		http.Error(w, "invalid AdmissionReview JSON", http.StatusBadRequest)
		return
	}

	if review.Request == nil {
		http.Error(w, "AdmissionReview.request is required", http.StatusBadRequest)
		return
	}

	req := review.Request
	resp := h.evaluateRequest(r.Context(), req, start)

	out := admissionv1.AdmissionReview{
		TypeMeta: metav1.TypeMeta{
			APIVersion: cmp.Or(review.APIVersion, admissionv1.SchemeGroupVersion.String()),
			Kind:       cmp.Or(review.Kind, "AdmissionReview"),
		},
		Response: resp,
	}

	payload, err := json.Marshal(out)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "failed to marshal AdmissionReview response", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func (h *Handler) evaluateRequest(
	ctx context.Context,
	req *admissionv1.AdmissionRequest,
	start time.Time,
) *admissionv1.AdmissionResponse {
	resp := &admissionv1.AdmissionResponse{UID: req.UID}

	result, valErr := h.validator.Validate(ctx, req)
	if valErr != nil {
		h.logger.ErrorContext(ctx, "validation error",
			"uid", string(req.UID),
			"namespace", req.Namespace,
			"name", req.Name,
			"kind", req.Kind.Kind,
			"operation", string(req.Operation),
			"error", valErr,
			"duration_ms", time.Since(start).Milliseconds(),
		)

		resp.Allowed = false
		resp.Result = &metav1.Status{
			Status:  metav1.StatusFailure,
			Code:    http.StatusInternalServerError,
			Reason:  metav1.StatusReasonInternalError,
			Message: valErr.Error(),
		}

		return resp
	}

	resp.Allowed = result.Allowed
	resp.Warnings = result.Warnings
	resp.AuditAnnotations = result.AuditAnnotations

	if !result.Allowed {
		resp.Result = &metav1.Status{
			Status:  metav1.StatusFailure,
			Code:    http.StatusForbidden,
			Reason:  metav1.StatusReasonForbidden,
			Message: cmp.Or(result.Message, "request denied by validating webhook"),
		}
	}

	logArgs := []any{
		"uid", string(req.UID),
		"namespace", req.Namespace,
		"name", req.Name,
		"kind", req.Kind.Kind,
		"operation", string(req.Operation),
		"allowed", resp.Allowed,
		"reason", result.Message,
		"duration_ms", time.Since(start).Milliseconds(),
	}
	if !resp.Allowed || len(result.Warnings) > 0 || len(result.AuditAnnotations) > 0 {
		h.logger.WarnContext(ctx, "admission decision", logArgs...)
	} else {
		h.logger.InfoContext(ctx, "admission decision", logArgs...)
	}

	return resp
}
