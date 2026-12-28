package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const serverConfigFilename = ".keewebxs-server.json"

type TLSConfigSettings struct {
	Mode     string `json:"mode"`     // "none" | "self-signed" | "custom"
	CertPath string `json:"certPath"` // used when Mode == "custom"
	KeyPath  string `json:"keyPath"`  // used when Mode == "custom"
	Hosts    string `json:"hosts"`    // optional comma-separated SANs for self-signed
}

type ServerConfig struct {
	TLS TLSConfigSettings `json:"tls"`
}

func defaultServerConfigFromEnv() ServerConfig {
	cfg := ServerConfig{
		TLS: TLSConfigSettings{
			Mode:     "none",
			CertPath: strings.TrimSpace(os.Getenv("TLS_CERT")),
			KeyPath:  strings.TrimSpace(os.Getenv("TLS_KEY")),
			Hosts:    strings.TrimSpace(os.Getenv("TLS_HOSTS")),
		},
	}

	envMode := strings.ToLower(strings.TrimSpace(os.Getenv("TLS_MODE")))
	switch envMode {
	case "self-signed", "custom", "none":
		cfg.TLS.Mode = envMode
	default:
		if strings.EqualFold(os.Getenv("TLS_SELF_SIGNED"), "true") || os.Getenv("TLS_SELF_SIGNED") == "1" {
			cfg.TLS.Mode = "self-signed"
		} else if cfg.TLS.CertPath != "" && cfg.TLS.KeyPath != "" {
			cfg.TLS.Mode = "custom"
		}
	}
	return cfg
}

func NormalizeTLSConfig(in TLSConfigSettings) (TLSConfigSettings, error) {
	out := TLSConfigSettings{
		Mode:     strings.ToLower(strings.TrimSpace(in.Mode)),
		CertPath: strings.TrimSpace(in.CertPath),
		KeyPath:  strings.TrimSpace(in.KeyPath),
		Hosts:    strings.TrimSpace(in.Hosts),
	}
	if out.Mode == "" {
		out.Mode = "none"
	}
	switch out.Mode {
	case "none", "self-signed", "custom":
	default:
		return out, NewHttpError(http.StatusBadRequest, `Invalid TLS mode. Expected "none", "self-signed", or "custom".`)
	}
	if out.Mode == "custom" {
		if out.CertPath == "" || out.KeyPath == "" {
			return out, NewHttpError(http.StatusBadRequest, "Both certificate path and private key path are required for custom TLS.")
		}
	}
	return out, nil
}

func LoadServerConfig(dataDir string) ServerConfig {
	cfgPath := filepath.Join(dataDir, serverConfigFilename)
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return defaultServerConfigFromEnv()
	}
	var cfg ServerConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return defaultServerConfigFromEnv()
	}
	norm, err := NormalizeTLSConfig(cfg.TLS)
	if err != nil {
		return defaultServerConfigFromEnv()
	}
	cfg.TLS = norm
	return cfg
}

func SaveServerConfig(dataDir string, cfg ServerConfig) (ServerConfig, string, error) {
	norm, err := NormalizeTLSConfig(cfg.TLS)
	if err != nil {
		return cfg, "", err
	}
	cfg.TLS = norm

	warning := ""
	if norm.Mode == "custom" {
		if _, err := os.Stat(norm.CertPath); err != nil {
			warning = fmt.Sprintf("Certificate file %q was not found yet. Make sure it is mounted/available before restarting.", norm.CertPath)
		} else if _, err := os.Stat(norm.KeyPath); err != nil {
			warning = fmt.Sprintf("Private key file %q was not found yet. Make sure it is mounted/available before restarting.", norm.KeyPath)
		}
	}

	if err := EnsureDataDir(dataDir); err != nil {
		return cfg, "", err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return cfg, "", err
	}
	cfgPath := filepath.Join(dataDir, serverConfigFilename)
	tmpPath := fmt.Sprintf("%s.%d.tmp", cfgPath, time.Now().UnixNano())
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return cfg, "", err
	}
	if err := os.Rename(tmpPath, cfgPath); err != nil {
		_ = os.Remove(tmpPath)
		return cfg, "", err
	}
	return cfg, warning, nil
}

// ResolveTLSFiles returns (certPath, keyPath, activeMode, error) for starting the HTTP(S) server.
// If mode is "self-signed", it automatically generates and persists an ECDSA P-256 certificate in DATA_DIR/.tls/.
func ResolveTLSFiles(dataDir string, cfg TLSConfigSettings) (string, string, string, error) {
	norm, err := NormalizeTLSConfig(cfg)
	if err != nil {
		return "", "", "none", err
	}

	switch norm.Mode {
	case "none":
		return "", "", "none", nil

	case "custom":
		if _, err := os.Stat(norm.CertPath); err != nil {
			return "", "", "none", fmt.Errorf("custom TLS certificate not readable (%s): %w", norm.CertPath, err)
		}
		if _, err := os.Stat(norm.KeyPath); err != nil {
			return "", "", "none", fmt.Errorf("custom TLS key not readable (%s): %w", norm.KeyPath, err)
		}
		return norm.CertPath, norm.KeyPath, "custom", nil

	case "self-signed":
		certPath, keyPath, err := ensureSelfSignedCert(dataDir, norm.Hosts)
		if err != nil {
			return "", "", "none", err
		}
		return certPath, keyPath, "self-signed", nil
	}

	return "", "", "none", nil
}

// BuildTLS13Config returns a tls.Config enforcing TLS 1.3 minimum.
func BuildTLS13Config() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
	}
}

func ensureSelfSignedCert(dataDir, hostsCSV string) (string, string, error) {
	tlsDir := filepath.Join(dataDir, ".tls")
	if err := os.MkdirAll(tlsDir, 0o700); err != nil {
		return "", "", fmt.Errorf("create tls dir: %w", err)
	}
	certPath := filepath.Join(tlsDir, "cert.pem")
	keyPath := filepath.Join(tlsDir, "key.pem")
	metaPath := filepath.Join(tlsDir, "hosts.txt")

	// Reuse existing certificate if present, valid for > 30 days, and hosts match
	if existingMeta, err := os.ReadFile(metaPath); err == nil && strings.TrimSpace(string(existingMeta)) == strings.TrimSpace(hostsCSV) {
		if certPEM, err := os.ReadFile(certPath); err == nil {
			if _, kerr := os.Stat(keyPath); kerr == nil {
				if block, _ := pem.Decode(certPEM); block != nil {
					if parsed, perr := x509.ParseCertificate(block.Bytes); perr == nil {
						if time.Until(parsed.NotAfter) > 30*24*time.Hour {
							return certPath, keyPath, nil
						}
					}
				}
			}
		}
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("generate ecdsa key: %w", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return "", "", fmt.Errorf("generate serial: %w", err)
	}

	dnsNames := []string{"localhost"}
	ipAddrs := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	dnsSeen := map[string]bool{"localhost": true}
	ipSeen := map[string]bool{"127.0.0.1": true, "::1": true}

	addHost := func(h string) {
		h = strings.TrimSpace(h)
		if h == "" {
			return
		}
		if ip := net.ParseIP(h); ip != nil {
			if !ipSeen[ip.String()] {
				ipSeen[ip.String()] = true
				ipAddrs = append(ipAddrs, ip)
			}
			return
		}
		lower := strings.ToLower(h)
		if !dnsSeen[lower] {
			dnsSeen[lower] = true
			dnsNames = append(dnsNames, lower)
		}
	}

	if hn, err := os.Hostname(); err == nil {
		addHost(hn)
	}
	if ifAddrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range ifAddrs {
			if ipNet, ok := a.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
				addHost(ipNet.IP.String())
			}
		}
	}
	for _, item := range strings.Split(hostsCSV, ",") {
		addHost(item)
	}

	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "KeeWebXS Local",
			Organization: []string{"KeeWebXS"},
		},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(365 * 24 * time.Hour), // <= 398 days for iOS/Android compatibility
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dnsNames,
		IPAddresses:           ipAddrs,
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", fmt.Errorf("create self-signed certificate: %w", err)
	}

	keyBytes, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", fmt.Errorf("marshal ecdsa key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return "", "", err
	}
	_ = os.WriteFile(metaPath, []byte(strings.TrimSpace(hostsCSV)), 0o600)

	return certPath, keyPath, nil
}

func tlsSettingsEqual(a, b TLSConfigSettings) bool {
	return a.Mode == b.Mode && a.CertPath == b.CertPath && a.KeyPath == b.KeyPath && a.Hosts == b.Hosts
}
