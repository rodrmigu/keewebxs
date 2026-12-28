package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"keewebxs"
	"keewebxs/server"
)

// Version can be overridden at build time via -ldflags "-X main.Version=...".
// When empty, it falls back to the embedded root VERSION file.
var Version = ""

func resolvedVersion() string {
	if v := strings.TrimSpace(Version); v != "" {
		return v
	}
	return keewebxs.Version()
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func probeHealth(scheme, port string) bool {
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS13,
				InsecureSkipVerify: true, // loopback healthcheck only
			},
		},
	}
	resp, err := client.Get(scheme + "://127.0.0.1:" + port + "/api/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func runHealthcheck(port, dataDir string) int {
	cfg := server.LoadServerConfig(dataDir)
	primary := "http"
	secondary := "https"
	if cfg.TLS.Mode != "none" {
		primary = "https"
		secondary = "http"
	}
	if probeHealth(primary, port) || probeHealth(secondary, port) {
		return 0
	}
	return 1
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "run HTTP/HTTPS healthcheck against local KeeWebXS server and exit")
	showVersion := flag.Bool("version", false, "print KeeWebXS version and exit")
	showVersionShort := flag.Bool("v", false, "print KeeWebXS version and exit (shorthand)")
	httpsFlag := flag.Bool("https", envBool("HTTPS", true), "enable HTTPS/TLS 1.3 if already configured (use --https=false or --no-https to force HTTP)")
	noHTTPSFlag := flag.Bool("no-https", false, "disable HTTPS/TLS and force plain HTTP (troubleshooting)")
	debugFlag := flag.Bool("debug", envBool("DEBUG", false), "enable verbose debug and HTTP request logging")
	flag.Parse()

	Version = resolvedVersion()

	if *showVersion || *showVersionShort {
		fmt.Println(Version)
		return
	}

	httpsExplicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "https" {
			httpsExplicit = true
		}
	})

	allowHTTPS := *httpsFlag && !*noHTTPSFlag
	debugMode := *debugFlag || envBool("LOG_REQUESTS", false)

	port := envOr("PORT", "3000")
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	dataDir, err := filepath.Abs(envOr("DATA_DIR", filepath.Join(cwd, "data")))
	if err != nil {
		log.Fatalf("invalid DATA_DIR: %v", err)
	}

	if *healthcheck {
		os.Exit(runHealthcheck(port, dataDir))
	}

	host := envOr("HOST", "0.0.0.0")
	distDir, err := filepath.Abs(envOr("DIST_DIR", filepath.Join(cwd, "dist")))
	if err != nil {
		log.Fatalf("invalid DIST_DIR: %v", err)
	}

	if err := server.EnsureDataDir(dataDir); err != nil {
		log.Fatalf("failed to create data directory %s: %v", dataDir, err)
	}

	serverCfg := server.LoadServerConfig(dataDir)
	effectiveTLS := serverCfg.TLS
	if !allowHTTPS {
		if serverCfg.TLS.Mode != "none" {
			log.Printf("[tls] HTTPS disabled via --no-https/--https=false; forcing plain HTTP (saved config mode=%s)", serverCfg.TLS.Mode)
		}
		effectiveTLS.Mode = "none"
	} else if httpsExplicit && serverCfg.TLS.Mode == "none" {
		log.Printf("[tls] --https specified, but TLS is not configured (mode=none). Staying on HTTP; configure TLS in Configuration first.")
	}

	certPath, keyPath, activeTLSMode, err := server.ResolveTLSFiles(dataDir, effectiveTLS)
	if err != nil {
		log.Fatalf("TLS configuration error: %v", err)
	}

	embedded := keewebxs.EmbeddedDistFS()
	app := server.NewServer(dataDir, distDir, embedded)
	app.Version = Version
	app.Debug = debugMode
	app.ActiveTLS = serverCfg.TLS
	app.ActiveTLS.Mode = activeTLSMode
	defer app.Close()

	httpServer := &http.Server{
		Addr:              host + ":" + port,
		Handler:           app,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	mode := "disk"
	if embedded != nil {
		mode = "embedded"
	}

	if debugMode {
		log.Printf("[debug] version=%s backend=go host=%s port=%s dataDir=%s frontend=%s savedTlsMode=%s activeTlsMode=%s allowHTTPS=%v",
			Version, host, port, dataDir, mode, serverCfg.TLS.Mode, activeTLSMode, allowHTTPS)
		if activeTLSMode != "none" {
			log.Printf("[debug] tls cert=%s key=%s hosts=%q", certPath, keyPath, serverCfg.TLS.Hosts)
		}
	}

	if activeTLSMode != "none" {
		httpServer.TLSConfig = server.BuildTLS13Config()
		fmt.Printf("KeeWebXS v%s (Go, TLS 1.3 %s) running on https://%s:%s (data dir: %s, frontend: %s)\n",
			Version, activeTLSMode, host, port, dataDir, mode)
		if err := httpServer.ListenAndServeTLS(certPath, keyPath); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTPS server failed: %v", err)
		}
		return
	}

	fmt.Printf("KeeWebXS v%s (Go) running on http://%s:%s (data dir: %s, frontend: %s)\n",
		Version, host, port, dataDir, mode)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("HTTP server failed: %v", err)
	}
}
