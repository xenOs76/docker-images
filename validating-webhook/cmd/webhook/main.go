// Command webhook runs the HTTPS Kubernetes ValidatingWebhookConfiguration
// admission server.
//
// Configuration is supplied via CLI flags with environment-variable defaults:
//
//   - -addr / WEBHOOK_ADDR: HTTPS listen address (default ":8443")
//   - -tls-cert-file / TLS_CERT_FILE: PEM certificate path (default "/etc/webhook/certs/tls.crt")
//   - -tls-key-file / TLS_KEY_FILE: PEM private key path (default "/etc/webhook/certs/tls.key")
//   - -required-labels / REQUIRED_LABELS: comma-separated required Pod labels (default "app.kubernetes.io/name")
//   - -disallow-latest-tag / DISALLOW_LATEST_TAG: reject ":latest" or untagged images (default true)
//   - -allowed-registries / ALLOWED_REGISTRIES: comma-separated allowed image registry prefixes (default empty)
//   - -audit-only / AUDIT_ONLY: allow Pods with violations while logging WARN
//     entries and attaching auditAnnotations (default false)
package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/xenOs76/docker-images/validating-webhook/internal/webhook"
)

// main installs OS signal handlers (SIGINT, SIGTERM) and starts the webhook server.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "validating-webhook: %v\n", err)
		os.Exit(1)
	}
}

type cliConfig struct {
	addr     string
	certFile string
	keyFile  string
	policy   webhook.PodPolicyConfig
}

func parseFlags(args []string) (cliConfig, error) {
	fs := flag.NewFlagSet("validating-webhook", flag.ContinueOnError)
	addr := fs.String("addr", cmp.Or(os.Getenv("WEBHOOK_ADDR"), ":8443"), "HTTPS listen address")
	certFile := fs.String(
		"tls-cert-file",
		cmp.Or(os.Getenv("TLS_CERT_FILE"), "/etc/webhook/certs/tls.crt"),
		"Path to TLS certificate PEM file",
	)
	keyFile := fs.String(
		"tls-key-file",
		cmp.Or(os.Getenv("TLS_KEY_FILE"), "/etc/webhook/certs/tls.key"),
		"Path to TLS private key PEM file",
	)
	requiredLabels := fs.String(
		"required-labels",
		envOrDefault("REQUIRED_LABELS", "app.kubernetes.io/name"),
		"Comma-separated required Pod label keys (empty to disable)",
	)
	disallowLatest := fs.Bool(
		"disallow-latest-tag",
		envBoolOrDefault("DISALLOW_LATEST_TAG", true),
		"Reject Pod images using :latest or no explicit tag/digest",
	)
	allowedRegistries := fs.String(
		"allowed-registries",
		os.Getenv("ALLOWED_REGISTRIES"),
		"Comma-separated allowed container image registry prefixes (empty to allow any)",
	)
	auditOnly := fs.Bool(
		"audit-only",
		envBoolOrDefault("AUDIT_ONLY", false),
		"Allow Pods with policy violations while logging WARN entries and attaching auditAnnotations",
	)

	if err := fs.Parse(args); err != nil {
		return cliConfig{}, err
	}

	return cliConfig{
		addr:     *addr,
		certFile: *certFile,
		keyFile:  *keyFile,
		policy: webhook.PodPolicyConfig{
			RequiredLabels:    splitCSV(*requiredLabels),
			DisallowLatestTag: *disallowLatest,
			AllowedRegistries: splitCSV(*allowedRegistries),
			AuditOnly:         *auditOnly,
		},
	}, nil
}

// run parses CLI flags, initializes the TLS certificate reloader and Pod
// validator, serves HTTPS admission requests until ctx is canceled or the
// listener fails, and then performs a graceful shutdown.
func run(ctx context.Context, args []string, logOut io.Writer) error {
	cli, err := parseFlags(args)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(logOut, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	reloader, err := webhook.NewCertReloader(cli.certFile, cli.keyFile)
	if err != nil {
		return fmt.Errorf("init TLS certificate reloader: %w", err)
	}

	handler := webhook.NewHandler(webhook.NewPodValidator(cli.policy), logger, reloader.Ready)

	srv := &http.Server{
		Addr:              cli.addr,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion:     tls.VersionTLS12,
			GetCertificate: reloader.GetCertificate,
		},
	}

	errCh := make(chan error, 1)

	go func() {
		logger.Info("starting validating webhook server",
			"addr", cli.addr,
			"required_labels", cli.policy.RequiredLabels,
			"disallow_latest_tag", cli.policy.DisallowLatestTag,
			"allowed_registries", cli.policy.AllowedRegistries,
			"audit_only", cli.policy.AuditOnly,
		)
		// Cert and key are served dynamically by TLSConfig.GetCertificate.
		if err := srv.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}

		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutting down validating webhook server")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}

		return <-errCh
	}
}

// envOrDefault returns the value of environment variable key when set
// (including when set to the empty string) and fallback when unset.
func envOrDefault(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}

	return fallback
}

// envBoolOrDefault parses a boolean environment variable ("1", "true", "yes"
// or "0", "false", "no", case-insensitive) and returns fallback if unset or
// unrecognized.
func envBoolOrDefault(key string, fallback bool) bool {
	val, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}

	switch strings.ToLower(strings.TrimSpace(val)) {
	case "1", "true", "yes":
		return true
	case "0", "false", "no":
		return false
	default:
		return fallback
	}
}

// splitCSV splits a comma-separated string into trimmed, non-empty elements.
// It returns nil when raw contains only whitespace.
func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	var out []string

	for part := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}

	return out
}
