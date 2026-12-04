package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xenOs76/docker-images/image-policy-webhook/internal/policy"
)

const testDigest = "sha256:8b965e7cdebebd0082ee56821d3f853a34cccb18762b0ed2dfd5f6fb9005f74c"

func postImageReview(t *testing.T, mux *http.ServeMux, endpoint, image string) ImageReview {
	t.Helper()

	payload := ImageReview{
		APIVersion: imagePolicyAPIVersion,
		Kind:       imageReviewKind,
		Spec: ImageReviewSpec{
			Namespace: "cks-supply",
			Containers: []ImageReviewContainerSpec{
				{Image: image},
			},
		},
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}

	var got ImageReview
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	return got
}

func TestHandler_ImageReviewEndpoints(t *testing.T) {
	ev := policy.NewEvaluator(policy.Config{
		RequireDigest:    true,
		ExemptNamespaces: []string{"kube-system"},
	})
	h := NewHandler(ev, nil, func() bool { return true })
	mux := h.Routes()

	for _, endpoint := range []string{"/image-review", "/validate"} {
		t.Run("deny_mutable_"+endpoint, func(t *testing.T) {
			got := postImageReview(t, mux, endpoint, "nginx:1.31.9-alpine-perl")
			if got.Status.Allowed {
				t.Fatal("expected Allowed=false, got true")
			}

			if got.Status.Reason == "" {
				t.Fatal("expected non-empty Reason")
			}
		})

		t.Run("allow_digest_"+endpoint, func(t *testing.T) {
			got := postImageReview(t, mux, endpoint, "nginx:1.31.9-alpine-perl@"+testDigest)
			if !got.Status.Allowed {
				t.Fatalf("expected Allowed=true, got false: %s", got.Status.Reason)
			}
		})
	}
}

func TestHandler_HealthAndInvalidRequests(t *testing.T) {
	ev := policy.NewEvaluator(policy.Config{})
	h := NewHandler(ev, nil, func() bool { return false })
	mux := h.Routes()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz status=%d, want 200", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz status=%d, want 503", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/image-review", bytes.NewBufferString("{bad-json"))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json status=%d, want 400", rec.Code)
	}
}

func TestHandler_HealthRoutesOnlyExposeProbes(t *testing.T) {
	ready := false
	ev := policy.NewEvaluator(policy.Config{})
	h := NewHandler(ev, nil, func() bool { return ready })
	mux := h.HealthRoutes()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz status=%d, want 200", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz (not ready) status=%d, want 503", rec.Code)
	}

	ready = true
	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("/readyz (ready) status=%d, want 200", rec.Code)
	}

	for _, endpoint := range []string{"/image-review", "/validate"} {
		req = httptest.NewRequest(http.MethodPost, endpoint, bytes.NewBufferString("{}"))
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s on HealthRoutes status=%d, want 404", endpoint, rec.Code)
		}
	}
}
