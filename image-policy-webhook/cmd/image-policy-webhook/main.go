// Command image-policy-webhook runs a Kubernetes ImagePolicyWebhook
// (imagepolicy.k8s.io/v1alpha1) HTTPS admission server, suitable for running
// as a control-plane static Pod (hostNetwork: true) or Deployment.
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

	"github.com/xenOs76/docker-images/image-policy-webhook/internal/policy"
	"github.com/xenOs76/docker-images/image-policy-webhook/internal/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "image-policy-webhook: %v\n", err)
		os.Exit(1)
	}
}

type cliConfig struct {
	addr         string
	healthAddr   string
	certFile     string
	keyFile      string
	clientCAFile string
	policy       policy.Config
}

func parseFlags(args []string) (cliConfig, error) {
	fs := flag.NewFlagSet("image-policy-webhook", flag.ContinueOnError)
	addr := fs.String("addr", cmp.Or(os.Getenv("WEBHOOK_ADDR"), "127.0.0.1:8444"), "HTTPS listen address")
	healthAddr := fs.String(
		"health-addr",
		envOrDefault("HEALTH_ADDR", "127.0.0.1:8081"),
		"Plain HTTP listen address for /healthz and /readyz probes (empty to disable)",
	)
	certFile := fs.String(
		"tls-cert-file",
		cmp.Or(os.Getenv("TLS_CERT_FILE"), "/etc/kubernetes/admission/certs/server.crt"),
		"Path to TLS certificate PEM file",
	)
	keyFile := fs.String(
		"tls-key-file",
		cmp.Or(os.Getenv("TLS_KEY_FILE"), "/etc/kubernetes/admission/certs/server.key"),
		"Path to TLS private key PEM file",
	)
	clientCAFile := fs.String(
		"tls-client-ca-file",
		os.Getenv("TLS_CLIENT_CA_FILE"),
		"Optional PEM CA bundle to require mTLS client certificates from kube-apiserver",
	)
	requireDigest := fs.Bool(
		"require-digest",
		envBoolOrDefault("REQUIRE_DIGEST", false),
		"Require immutable @sha256:<64-hex> digest on all images",
	)
	disallowLatest := fs.Bool(
		"disallow-latest-tag",
		envBoolOrDefault("DISALLOW_LATEST_TAG", true),
		"Reject :latest or untagged images",
	)
	allowedRegistries := fs.String(
		"allowed-registries",
		os.Getenv("ALLOWED_REGISTRIES"),
		"Comma-separated allowed registry prefixes (empty allows any)",
	)
	deniedSubstrings := fs.String(
		"denied-substrings",
		os.Getenv("DENIED_SUBSTRINGS"),
		"Comma-separated denied image substrings (case-insensitive)",
	)
	exemptNamespaces := fs.String(
		"exempt-namespaces",
		envOrDefault("EXEMPT_NAMESPACES", "kube-system"),
		"Comma-separated namespaces exempt from image checks",
	)
	auditOnly := fs.Bool(
		"audit-only",
		envBoolOrDefault("AUDIT_ONLY", false),
		"Log and annotate violations without denying pods",
	)

	if err := fs.Parse(args); err != nil {
		return cliConfig{}, err
	}

	return cliConfig{
		addr:         *addr,
		healthAddr:   strings.TrimSpace(*healthAddr),
		certFile:     *certFile,
		keyFile:      *keyFile,
		clientCAFile: strings.TrimSpace(*clientCAFile),
		policy: policy.Config{
			RequireDigest:     *requireDigest,
			DisallowLatestTag: *disallowLatest,
			AllowedRegistries: splitCSV(*allowedRegistries),
			DeniedSubstrings:  splitCSV(*deniedSubstrings),
			ExemptNamespaces:  splitCSV(*exemptNamespaces),
			AuditOnly:         *auditOnly,
		},
	}, nil
}

func buildTLSConfig(reloader *server.CertReloader, clientCAFile string) (*tls.Config, error) {
	tlsCfg := &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: reloader.GetCertificate,
	}

	if clientCAFile == "" {
		return tlsCfg, nil
	}

	pool, err := server.LoadClientCAPool(clientCAFile)
	if err != nil {
		return nil, fmt.Errorf("init mTLS client CA: %w", err)
	}

	tlsCfg.ClientCAs = pool
	tlsCfg.ClientAuth = tls.RequireAndVerifyClientCert

	return tlsCfg, nil
}

func shutdownServers(srv, healthSrv *http.Server) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var errs []error
	if err := srv.Shutdown(shutdownCtx); err != nil {
		errs = append(errs, fmt.Errorf("shutdown https server: %w", err))
	}

	if healthSrv != nil {
		if err := healthSrv.Shutdown(shutdownCtx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown health server: %w", err))
		}
	}

	return errors.Join(errs...)
}

func newServers(cli cliConfig, handler *server.Handler, tlsCfg *tls.Config) (httpsSrv, healthSrv *http.Server) {
	httpsSrv = &http.Server{
		Addr:              cli.addr,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		TLSConfig:         tlsCfg,
	}

	if cli.healthAddr != "" {
		healthSrv = &http.Server{
			Addr:              cli.healthAddr,
			Handler:           handler.HealthRoutes(),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       5 * time.Second,
			WriteTimeout:      5 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
	}

	return httpsSrv, healthSrv
}

func run(ctx context.Context, args []string, logOut io.Writer) error {
	cli, err := parseFlags(args)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(logOut, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	reloader, err := server.NewCertReloader(cli.certFile, cli.keyFile)
	if err != nil {
		return fmt.Errorf("init TLS certificate reloader: %w", err)
	}

	tlsCfg, err := buildTLSConfig(reloader, cli.clientCAFile)
	if err != nil {
		return err
	}

	handler := server.NewHandler(policy.NewEvaluator(cli.policy), logger, reloader.Ready)
	srv, healthSrv := newServers(cli, handler, tlsCfg)
	errCh := make(chan error, 2)

	go func() {
		logger.Info("starting image-policy-webhook server",
			"addr", cli.addr,
			"health_addr", cli.healthAddr,
			"mtls", cli.clientCAFile != "",
			"require_digest", cli.policy.RequireDigest,
			"disallow_latest_tag", cli.policy.DisallowLatestTag,
			"allowed_registries", cli.policy.AllowedRegistries,
			"denied_substrings", cli.policy.DeniedSubstrings,
			"exempt_namespaces", cli.policy.ExemptNamespaces,
			"audit_only", cli.policy.AuditOnly,
		)

		if err := srv.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("https server: %w", err)
		}
	}()

	if healthSrv != nil {
		go func() {
			if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("health server: %w", err)
			}
		}()
	}

	select {
	case err := <-errCh:
		return errors.Join(err, shutdownServers(srv, healthSrv))
	case <-ctx.Done():
		logger.Info("shutting down image-policy-webhook server")
		return shutdownServers(srv, healthSrv)
	}
}

func envOrDefault(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}

	return fallback
}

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
