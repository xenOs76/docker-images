package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admission/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func TestHandlerHealthAndReady(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("healthz returns 200", func(t *testing.T) {
		t.Parallel()

		h := NewHandler(ValidatorFunc(func(context.Context, *admissionv1.AdmissionRequest) (Result, error) {
			return Result{Allowed: true}, nil
		}), logger, func() bool { return false })

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
		h.Routes().ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "ok\n", rec.Body.String())
	})

	t.Run("readyz reflects readiness callback", func(t *testing.T) {
		t.Parallel()

		ready := false
		h := NewHandler(ValidatorFunc(func(context.Context, *admissionv1.AdmissionRequest) (Result, error) {
			return Result{Allowed: true}, nil
		}), logger, func() bool { return ready })

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
		h.Routes().ServeHTTP(rec, req)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)

		ready = true
		rec = httptest.NewRecorder()
		req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
		h.Routes().ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
	})
}

func sampleAdmissionReview() admissionv1.AdmissionReview {
	return admissionv1.AdmissionReview{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "admission.k8s.io/v1",
			Kind:       "AdmissionReview",
		},
		Request: &admissionv1.AdmissionRequest{
			UID:       types.UID("uid-1234"),
			Namespace: "default",
			Name:      "demo-pod",
			Kind:      metav1.GroupVersionKind{Version: "v1", Kind: "Pod"},
			Operation: admissionv1.Create,
		},
	}
}

func marshalAdmissionReview(t *testing.T, rev admissionv1.AdmissionReview) []byte {
	t.Helper()

	b, err := json.Marshal(rev)
	require.NoError(t, err)

	return b
}

func TestHandlerValidateDecisions(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sample := sampleAdmissionReview()
	body := marshalAdmissionReview(t, sample)

	tests := []struct {
		name        string
		contentType string
		validator   Validator
		wantAllowed bool
		wantCode    int32
		wantMsg     string
	}{
		{
			name:        "allowed admission request echoes UID",
			contentType: "application/json",
			validator: ValidatorFunc(func(context.Context, *admissionv1.AdmissionRequest) (Result, error) {
				return Result{Allowed: true}, nil
			}),
			wantAllowed: true,
		},
		{
			name:        "denied admission request returns HTTP 200 with 403 status",
			contentType: "application/json; charset=utf-8",
			validator: ValidatorFunc(func(context.Context, *admissionv1.AdmissionRequest) (Result, error) {
				return Result{Allowed: false, Message: "missing label"}, nil
			}),
			wantAllowed: false,
			wantCode:    http.StatusForbidden,
			wantMsg:     "missing label",
		},
		{
			name:        "validator error returns HTTP 200 with Allowed=false and 500 status",
			contentType: "application/json",
			validator: ValidatorFunc(func(context.Context, *admissionv1.AdmissionRequest) (Result, error) {
				return Result{}, errors.New("boom")
			}),
			wantAllowed: false,
			wantCode:    http.StatusInternalServerError,
			wantMsg:     "boom",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := NewHandler(tc.validator, logger, nil)
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/validate", bytes.NewReader(body))
			req.Header.Set("Content-Type", tc.contentType)

			h.Routes().ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)

			var out admissionv1.AdmissionReview
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
			require.Equal(t, "admission.k8s.io/v1", out.APIVersion)
			require.Equal(t, "AdmissionReview", out.Kind)
			require.NotNil(t, out.Response)
			require.Equal(t, sample.Request.UID, out.Response.UID)
			require.Equal(t, tc.wantAllowed, out.Response.Allowed)

			if tc.wantCode != 0 {
				require.NotNil(t, out.Response.Result)
				require.Equal(t, tc.wantCode, out.Response.Result.Code)
				require.Equal(t, tc.wantMsg, out.Response.Result.Message)
			}
		})
	}
}

func TestHandlerValidateProtocolErrors(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	allowAll := ValidatorFunc(func(context.Context, *admissionv1.AdmissionRequest) (Result, error) {
		return Result{Allowed: true}, nil
	})

	tests := []struct {
		name        string
		method      string
		contentType string
		body        []byte
		wantHTTP    int
	}{
		{
			name:        "rejects GET method with 405",
			method:      http.MethodGet,
			contentType: "application/json",
			wantHTTP:    http.StatusMethodNotAllowed,
		},
		{
			name:        "rejects non-JSON Content-Type with 415",
			method:      http.MethodPost,
			contentType: "text/plain",
			body:        []byte(`{}`),
			wantHTTP:    http.StatusUnsupportedMediaType,
		},
		{
			name:        "rejects malformed JSON with 400",
			method:      http.MethodPost,
			contentType: "application/json",
			body:        []byte(`{bad`),
			wantHTTP:    http.StatusBadRequest,
		},
		{
			name:        "rejects missing request field with 400",
			method:      http.MethodPost,
			contentType: "application/json",
			body:        []byte(`{"apiVersion":"admission.k8s.io/v1","kind":"AdmissionReview"}`),
			wantHTTP:    http.StatusBadRequest,
		},
		{
			name:        "rejects oversized body with 413",
			method:      http.MethodPost,
			contentType: "application/json",
			body:        []byte(strings.Repeat("a", int(defaultMaxBodyBytes)+16)),
			wantHTTP:    http.StatusRequestEntityTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := NewHandler(allowAll, logger, nil)
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), tc.method, "/validate", bytes.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)

			h.Routes().ServeHTTP(rec, req)
			require.Equal(t, tc.wantHTTP, rec.Code)
		})
	}
}

func TestHandlerValidateAuditOnlyResponse(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewHandler(ValidatorFunc(func(context.Context, *admissionv1.AdmissionRequest) (Result, error) {
		return Result{
			Allowed:  true,
			Message:  "missing required label",
			Warnings: []string{"audit-only: missing required label"},
			AuditAnnotations: map[string]string{
				AuditWarningAnnotationKey: "missing required label",
			},
		}, nil
	}), logger, nil)

	body, err := json.Marshal(admissionv1.AdmissionReview{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "admission.k8s.io/v1",
			Kind:       "AdmissionReview",
		},
		Request: &admissionv1.AdmissionRequest{
			UID:       types.UID("uid-audit"),
			Namespace: "default",
			Name:      "audit-pod",
			Kind:      metav1.GroupVersionKind{Version: "v1", Kind: "Pod"},
			Operation: admissionv1.Create,
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/validate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.Routes().ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var out admissionv1.AdmissionReview
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	require.NotNil(t, out.Response)
	require.True(t, out.Response.Allowed)
	require.Equal(t, types.UID("uid-audit"), out.Response.UID)
	require.Equal(t, []string{"audit-only: missing required label"}, out.Response.Warnings)
	require.Equal(t, "missing required label", out.Response.AuditAnnotations[AuditWarningAnnotationKey])
}
