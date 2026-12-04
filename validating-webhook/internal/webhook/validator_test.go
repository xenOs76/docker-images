package webhook

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

type podValidatorTestCase struct {
	name           string
	cfg            PodPolicyConfig
	req            *admissionv1.AdmissionRequest
	wantAllowed    bool
	wantMsgContain string
	wantErr        bool
}

func defaultPodPolicyConfig() PodPolicyConfig {
	return PodPolicyConfig{
		RequiredLabels:    []string{"app.kubernetes.io/name"},
		DisallowLatestTag: true,
		AllowedRegistries: []string{"registry.example.com"},
	}
}

func mustMarshalPod(t *testing.T, pod corev1.Pod) runtime.RawExtension {
	t.Helper()

	b, err := json.Marshal(pod)
	require.NoError(t, err)

	return runtime.RawExtension{Raw: b}
}

func podRequest(t *testing.T, op admissionv1.Operation, pod corev1.Pod) *admissionv1.AdmissionRequest {
	t.Helper()

	return &admissionv1.AdmissionRequest{
		Kind:      metav1.GroupVersionKind{Group: "", Version: "v1", Kind: "Pod"},
		Operation: op,
		Object:    mustMarshalPod(t, pod),
	}
}

func runPodValidatorCases(t *testing.T, tests []podValidatorTestCase) {
	t.Helper()

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			v := NewPodValidator(tc.cfg)

			res, err := v.Validate(t.Context(), tc.req)
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantAllowed, res.Allowed)

			if tc.wantMsgContain != "" {
				require.Contains(t, res.Message, tc.wantMsgContain)
			}
		})
	}
}

func podWithContainer(name string, labels map[string]string, image string) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "app", Image: image}},
		},
	}
}

func TestPodValidatorAllowed(t *testing.T) {
	t.Parallel()

	cfg := defaultPodPolicyConfig()
	labels := map[string]string{"app.kubernetes.io/name": "demo"}

	runPodValidatorCases(t, []podValidatorTestCase{
		{
			name: "valid pod with pinned tag and required label",
			cfg:  cfg,
			req: podRequest(
				t,
				admissionv1.Create,
				podWithContainer("good-pod", labels, "registry.example.com/org/demo:v1.2.3"),
			),
			wantAllowed: true,
		},
		{
			name: "valid pod with digest pin",
			cfg:  cfg,
			req: podRequest(
				t,
				admissionv1.Update,
				podWithContainer("digest-pod", labels, "registry.example.com/org/demo@sha256:abcdef123456"),
			),
			wantAllowed: true,
		},
		{
			name: "allows non-Pod resources",
			cfg:  cfg,
			req: &admissionv1.AdmissionRequest{
				Kind:      metav1.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
				Operation: admissionv1.Create,
				Object:    runtime.RawExtension{Raw: []byte(`{}`)},
			},
			wantAllowed: true,
		},
		{
			name: "allows DELETE operation",
			cfg:  cfg,
			req: &admissionv1.AdmissionRequest{
				Kind:      metav1.GroupVersionKind{Group: "", Version: "v1", Kind: "Pod"},
				Operation: admissionv1.Delete,
			},
			wantAllowed: true,
		},
	})
}

func TestPodValidatorDenied(t *testing.T) {
	t.Parallel()

	cfg := defaultPodPolicyConfig()
	labels := map[string]string{"app.kubernetes.io/name": "demo"}

	runPodValidatorCases(t, []podValidatorTestCase{
		{
			name: "denied missing required label",
			cfg:  cfg,
			req: podRequest(
				t,
				admissionv1.Create,
				podWithContainer("no-label", nil, "registry.example.com/org/demo:v1.0.0"),
			),
			wantMsgContain: `missing required label "app.kubernetes.io/name"`,
		},
		{
			name: "denied latest tag",
			cfg:  cfg,
			req: podRequest(
				t,
				admissionv1.Create,
				podWithContainer("latest-pod", labels, "registry.example.com/org/demo:latest"),
			),
			wantMsgContain: "explicit non-latest tag or digest",
		},
		{
			name: "denied implicit tag with registry port",
			cfg:  PodPolicyConfig{DisallowLatestTag: true},
			req: podRequest(t, admissionv1.Create, corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: "port-no-tag"},
				Spec: corev1.PodSpec{
					InitContainers: []corev1.Container{
						{Name: "init", Image: "registry.example.com:5000/org/demo"},
					},
				},
			}),
			wantMsgContain: `initContainer "init"`,
		},
		{
			name: "denied disallowed registry",
			cfg:  cfg,
			req: podRequest(
				t,
				admissionv1.Create,
				podWithContainer("wrong-reg", labels, "docker.io/library/nginx:1.27"),
			),
			wantMsgContain: "not from an allowed registry",
		},
		{
			name: "returns error on malformed Pod JSON",
			cfg:  cfg,
			req: &admissionv1.AdmissionRequest{
				Kind:      metav1.GroupVersionKind{Group: "", Version: "v1", Kind: "Pod"},
				Operation: admissionv1.Create,
				Object:    runtime.RawExtension{Raw: []byte(`{not-json`)},
			},
			wantErr: true,
		},
	})
}

func TestPodValidatorAuditOnly(t *testing.T) {
	t.Parallel()

	podBytes, err := json.Marshal(corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "audit-pod"},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{Name: "app", Image: "nginx:latest"},
			},
		},
	})
	require.NoError(t, err)

	v := NewPodValidator(PodPolicyConfig{
		RequiredLabels:    []string{"app.kubernetes.io/name"},
		DisallowLatestTag: true,
		AuditOnly:         true,
	})

	res, err := v.Validate(t.Context(), &admissionv1.AdmissionRequest{
		Kind:      metav1.GroupVersionKind{Group: "", Version: "v1", Kind: "Pod"},
		Operation: admissionv1.Create,
		Object:    runtime.RawExtension{Raw: podBytes},
	})
	require.NoError(t, err)
	require.True(t, res.Allowed)
	require.Contains(t, res.Message, `missing required label "app.kubernetes.io/name"`)
	require.Contains(t, res.Message, "explicit non-latest tag or digest")
	require.Len(t, res.Warnings, 1)
	require.Contains(t, res.Warnings[0], "audit-only:")
	require.Equal(t, res.Message, res.AuditAnnotations[AuditWarningAnnotationKey])
}
