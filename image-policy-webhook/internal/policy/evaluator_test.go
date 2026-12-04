package policy

import "testing"

const validDigest = "sha256:8b965e7cdebebd0082ee56821d3f853a34cccb18762b0ed2dfd5f6fb9005f74c"

func TestEvaluator_RequireDigest(t *testing.T) {
	ev := NewEvaluator(Config{
		RequireDigest:     true,
		DisallowLatestTag: true,
		ExemptNamespaces:  []string{"kube-system"},
	})

	tests := []struct {
		name        string
		ns          string
		images      []string
		wantAllowed bool
		wantExempt  bool
	}{
		{
			name:        "pinned digest allowed",
			ns:          "cks-supply",
			images:      []string{"nginx:1.31.9-alpine-perl@" + validDigest},
			wantAllowed: true,
		},
		{
			name:        "mutable tag denied",
			ns:          "cks-supply",
			images:      []string{"nginx:1.31.9-alpine-perl"},
			wantAllowed: false,
		},
		{
			name:        "latest tag denied",
			ns:          "cks-supply",
			images:      []string{"nginx:latest"},
			wantAllowed: false,
		},
		{
			name:        "short invalid digest denied",
			ns:          "cks-supply",
			images:      []string{"nginx@sha256:deadbeef"},
			wantAllowed: false,
		},
		{
			name:        "exempt namespace allowed without digest",
			ns:          "kube-system",
			images:      []string{"registry.k8s.io/coredns/coredns:v1.11.3"},
			wantAllowed: true,
			wantExempt:  true,
		},
		{
			name:        "multi-container one bad image denies pod",
			ns:          "cks-supply",
			images:      []string{"nginx@" + validDigest, "busybox:1.36"},
			wantAllowed: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := ev.Evaluate(tc.ns, tc.images)
			if res.Allowed != tc.wantAllowed {
				t.Fatalf("Allowed=%v, want %v (reason=%q)", res.Allowed, tc.wantAllowed, res.Reason)
			}

			if res.Exempt != tc.wantExempt {
				t.Fatalf("Exempt=%v, want %v", res.Exempt, tc.wantExempt)
			}

			if !tc.wantAllowed && res.Reason == "" {
				t.Fatal("expected non-empty Reason when denied")
			}
		})
	}
}

func TestEvaluator_DeniedSubstringsAndRegistries(t *testing.T) {
	ev := NewEvaluator(Config{
		DisallowLatestTag: true,
		AllowedRegistries: []string{"registry.example.com", "registry.k8s.io"},
		DeniedSubstrings:  []string{"blocked-image"},
	})

	if res := ev.Evaluate("demo-ns", []string{"registry.example.com/org/app:v1"}); !res.Allowed {
		t.Fatalf("expected allowed, got denied: %s", res.Reason)
	}

	if res := ev.Evaluate("demo-ns", []string{"registry.example.com/org/blocked-image:v1"}); res.Allowed {
		t.Fatal("expected denied-substring rejection")
	}

	if res := ev.Evaluate("demo-ns", []string{"docker.io/library/nginx:1.27"}); res.Allowed {
		t.Fatal("expected disallowed registry rejection")
	}
}

func TestEvaluator_AuditOnly(t *testing.T) {
	ev := NewEvaluator(Config{
		RequireDigest: true,
		AuditOnly:     true,
	})

	res := ev.Evaluate("default", []string{"nginx:latest"})
	if !res.Allowed {
		t.Fatal("expected Allowed=true in AuditOnly mode")
	}

	if res.AuditAnnotations["image-policy.os76.xyz/warning"] == "" {
		t.Fatal("expected warning audit annotation in AuditOnly mode")
	}

	if len(res.Violations) != 1 {
		t.Fatalf("expected 1 violation recorded, got %d", len(res.Violations))
	}
}
