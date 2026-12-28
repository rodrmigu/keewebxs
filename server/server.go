package server

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tobischo/gokeepasslib/v3"

	"keewebxs"
)

const (
	maxBodyBytes      = 25 * 1024 * 1024 // 25 MB
	sessionMaxIdleDur = time.Hour
)

type vaultSession struct {
	mu           sync.Mutex
	db           *gokeepasslib.Database
	filename     string
	lastActivity time.Time
}

type Server struct {
	DataDir      string
	DistDir      string
	EmbeddedDist fs.FS
	Version      string
	ActiveTLS    TLSConfigSettings
	Debug        bool

	sessionsMu sync.RWMutex
	sessions   map[string]*vaultSession
	stopCh     chan struct{}
	stopOnce   sync.Once
}

func NewServer(dataDir, distDir string, embeddedDist fs.FS) *Server {
	s := &Server{
		DataDir:      dataDir,
		DistDir:      distDir,
		EmbeddedDist: embeddedDist,
		Version:      keewebxs.Version(),
		ActiveTLS:    TLSConfigSettings{Mode: "none"},
		sessions:     make(map[string]*vaultSession),
		stopCh:       make(chan struct{}),
	}
	go s.cleanupLoop()
	return s
}

func (s *Server) Close() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
}

func (s *Server) cleanupLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			now := time.Now()
			s.sessionsMu.Lock()
			for tok, sess := range s.sessions {
				sess.mu.Lock()
				expired := now.Sub(sess.lastActivity) > sessionMaxIdleDur
				sess.mu.Unlock()
				if expired {
					delete(s.sessions, tok)
				}
			}
			s.sessionsMu.Unlock()
		}
	}
}

func (s *Server) createSession(db *gokeepasslib.Database, filename string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(raw)
	s.sessionsMu.Lock()
	s.sessions[tok] = &vaultSession{
		db:           db,
		filename:     filename,
		lastActivity: time.Now(),
	}
	s.sessionsMu.Unlock()
	return tok, nil
}

func (s *Server) requireSession(r *http.Request) (*vaultSession, error) {
	tok := r.Header.Get("X-Vault-Token")
	if tok == "" {
		return nil, NewHttpError(http.StatusUnauthorized, "Vault is locked. Please unlock it first.")
	}
	s.sessionsMu.RLock()
	sess, ok := s.sessions[tok]
	s.sessionsMu.RUnlock()
	if !ok {
		return nil, NewHttpError(http.StatusUnauthorized, "Session expired or vault locked. Please unlock again.")
	}
	sess.mu.Lock()
	sess.lastActivity = time.Now()
	sess.mu.Unlock()
	return sess, nil
}

func writeSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
}

func sendJSON(w http.ResponseWriter, status int, data any) {
	body, err := json.Marshal(data)
	if err != nil {
		body = []byte(`{"error":"Internal server error."}`)
		status = http.StatusInternalServerError
	}
	writeSecurityHeaders(w)
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (s *Server) sendError(w http.ResponseWriter, err error) {
	var httpErr *HttpError
	if errors.As(err, &httpErr) {
		if s.Debug {
			log.Printf("[debug][api %d] %s", httpErr.Status, httpErr.Message)
		}
		sendJSON(w, httpErr.Status, map[string]string{"error": httpErr.Message})
		return
	}
	log.Printf("[server error] %v", err)
	sendJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
}

func readJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	limited := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return NewHttpError(http.StatusRequestEntityTooLarge, "Request payload too large (max 25 MB).")
		}
		return NewHttpError(http.StatusBadRequest, "Could not read request body.")
	}
	if len(bytesTrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return NewHttpError(http.StatusBadRequest, "Invalid JSON request body.")
	}
	return nil
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(b []byte) (int, error) {
	if sr.status == 0 {
		sr.status = http.StatusOK
	}
	n, err := sr.ResponseWriter.Write(b)
	sr.bytes += n
	return n, err
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.Version != "" {
		w.Header().Set("X-KeeWebXS-Version", s.Version)
	}
	var rec *statusRecorder
	var start time.Time
	if s.Debug || os.Getenv("LOG_REQUESTS") == "1" || os.Getenv("DEBUG") == "1" {
		start = time.Now()
		rec = &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		w = rec
		defer func() {
			enc := rec.Header().Get("Content-Encoding")
			if enc == "" {
				enc = "plain"
			}
			log.Printf("[req] %s %s %s -> %d (%dB, %s, %s) ua=%q",
				r.RemoteAddr, r.Method, r.URL.RequestURI(), rec.status, rec.bytes,
				enc, time.Since(start).Round(time.Millisecond), r.UserAgent())
		}()
	}
	escapedPath := r.URL.EscapedPath()
	if strings.HasPrefix(escapedPath, "/api/") {
		s.handleAPI(w, r, escapedPath)
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	s.serveStatic(w, r, r.URL.Path)
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request, pathname string) {
	method := r.Method

	switch {
	case method == http.MethodGet && pathname == "/api/health":
		activeMode := s.ActiveTLS.Mode
		if activeMode == "" {
			activeMode = "none"
		}
		sendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"version": s.Version,
			"backend": "go",
			"tlsMode": activeMode,
		})
		return

	case method == http.MethodGet && pathname == "/api/server/config":
		if _, err := s.requireSession(r); err != nil {
			s.sendError(w, err)
			return
		}
		saved := LoadServerConfig(s.DataDir)
		activeMode := s.ActiveTLS.Mode
		if activeMode == "" {
			activeMode = "none"
		}
		sendJSON(w, http.StatusOK, map[string]any{
			"tls":             saved.TLS,
			"activeTlsMode":   activeMode,
			"restartRequired": !tlsSettingsEqual(saved.TLS, s.ActiveTLS),
			"version":         s.Version,
			"backend":         "go",
		})
		return

	case method == http.MethodPut && pathname == "/api/server/config":
		if _, err := s.requireSession(r); err != nil {
			s.sendError(w, err)
			return
		}
		var body struct {
			TLS TLSConfigSettings `json:"tls"`
		}
		if err := readJSONBody(w, r, &body); err != nil {
			s.sendError(w, err)
			return
		}
		saved, warning, err := SaveServerConfig(s.DataDir, ServerConfig{TLS: body.TLS})
		if err != nil {
			s.sendError(w, err)
			return
		}
		activeMode := s.ActiveTLS.Mode
		if activeMode == "" {
			activeMode = "none"
		}
		sendJSON(w, http.StatusOK, map[string]any{
			"tls":             saved.TLS,
			"activeTlsMode":   activeMode,
			"restartRequired": !tlsSettingsEqual(saved.TLS, s.ActiveTLS),
			"warning":         warning,
		})
		return

	case method == http.MethodGet && pathname == "/api/vaults":
		vaults, err := ListVaults(s.DataDir)
		if err != nil {
			s.sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{"vaults": vaults})
		return

	case method == http.MethodPost && pathname == "/api/vaults/create":
		var body struct {
			Filename             string `json:"filename"`
			Password             string `json:"password"`
			CreateDefaultFolders *bool  `json:"createDefaultFolders"`
		}
		if err := readJSONBody(w, r, &body); err != nil {
			s.sendError(w, err)
			return
		}
		defaultFolders := true
		if body.CreateDefaultFolders != nil {
			defaultFolders = *body.CreateDefaultFolders
		}
		db, filename, err := CreateVault(s.DataDir, body.Filename, body.Password, defaultFolders)
		if err != nil {
			s.sendError(w, err)
			return
		}
		token, err := s.createSession(db, filename)
		if err != nil {
			s.sendError(w, err)
			return
		}
		sendJSON(w, http.StatusCreated, map[string]any{
			"token": token,
			"vault": SerializeVault(db, filename),
		})
		return

	case method == http.MethodPost && pathname == "/api/vaults/unlock":
		var body struct {
			Filename      string `json:"filename"`
			Password      string `json:"password"`
			KeyFileBase64 string `json:"keyFileBase64"`
		}
		if err := readJSONBody(w, r, &body); err != nil {
			s.sendError(w, err)
			return
		}
		db, filename, err := UnlockVault(s.DataDir, body.Filename, body.Password, body.KeyFileBase64)
		if err != nil {
			s.sendError(w, err)
			return
		}
		token, err := s.createSession(db, filename)
		if err != nil {
			s.sendError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{
			"token": token,
			"vault": SerializeVault(db, filename),
		})
		return

	case method == http.MethodPost && pathname == "/api/vaults/import":
		var body struct {
			OriginalFilename string `json:"originalFilename"`
			TargetFilename   string `json:"targetFilename"`
			Password         string `json:"password"`
			ExportPassword   string `json:"exportPassword"`
			ContentBase64    string `json:"contentBase64"`
		}
		if err := readJSONBody(w, r, &body); err != nil {
			s.sendError(w, err)
			return
		}
		format, err := DetectImportFormat(body.OriginalFilename)
		if err != nil {
			s.sendError(w, err)
			return
		}
		if body.ContentBase64 == "" {
			s.sendError(w, NewHttpError(http.StatusBadRequest, "File content is required."))
			return
		}
		fileBytes, err := base64.StdEncoding.DecodeString(body.ContentBase64)
		if err != nil {
			s.sendError(w, NewHttpError(http.StatusBadRequest, "Invalid base64 file content."))
			return
		}

		if format == "kdbx" {
			filename, err := ImportKdbxFile(s.DataDir, body.OriginalFilename, body.TargetFilename, fileBytes)
			if err != nil {
				s.sendError(w, err)
				return
			}
			sendJSON(w, http.StatusCreated, map[string]any{
				"format":   "kdbx",
				"filename": filename,
			})
			return
		}

		targetName := body.TargetFilename
		if strings.TrimSpace(targetName) == "" {
			ext := filepath.Ext(body.OriginalFilename)
			targetName = strings.TrimSuffix(filepath.Base(body.OriginalFilename), ext)
			if targetName == "" {
				targetName = "imported"
			}
		}
		textContent := string(fileBytes)

		var (
			db       *gokeepasslib.Database
			filename string
			stats    ImportStats
		)
		if format == "json" {
			if IsProtectedJSON(textContent) {
				decryptPass := body.ExportPassword
				if decryptPass == "" {
					decryptPass = body.Password
				}
				decrypted, decErr := DecryptProtectedJSON(textContent, decryptPass)
				if decErr != nil {
					s.sendError(w, decErr)
					return
				}
				textContent = decrypted
			}
			db, filename, stats, err = ImportVaultWardenJSON(s.DataDir, targetName, body.Password, textContent)
		} else {
			db, filename, stats, err = ImportCSVFile(s.DataDir, targetName, body.Password, textContent)
		}
		if err != nil {
			s.sendError(w, err)
			return
		}
		token, err := s.createSession(db, filename)
		if err != nil {
			s.sendError(w, err)
			return
		}
		sendJSON(w, http.StatusCreated, map[string]any{
			"format":   format,
			"filename": filename,
			"stats":    stats,
			"token":    token,
			"vault":    SerializeVault(db, filename),
		})
		return

	case method == http.MethodPost && pathname == "/api/vault/export/json":
		sess, err := s.requireSession(r)
		if err != nil {
			s.sendError(w, err)
			return
		}
		var body struct {
			Password string `json:"password"`
		}
		if err := readJSONBody(w, r, &body); err != nil {
			s.sendError(w, err)
			return
		}
		sess.mu.Lock()
		exportFilename, content, expErr := ExportProtectedJSON(sess.db, sess.filename, body.Password)
		sess.mu.Unlock()
		if expErr != nil {
			s.sendError(w, expErr)
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{
			"filename": exportFilename,
			"content":  content,
		})
		return

	case method == http.MethodGet && pathname == "/api/vault":
		sess, err := s.requireSession(r)
		if err != nil {
			s.sendError(w, err)
			return
		}
		sess.mu.Lock()
		payload := SerializeVault(sess.db, sess.filename)
		sess.mu.Unlock()
		sendJSON(w, http.StatusOK, map[string]any{"vault": payload})
		return

	case method == http.MethodPost && pathname == "/api/vault/lock":
		tok := r.Header.Get("X-Vault-Token")
		if tok != "" {
			s.sessionsMu.Lock()
			delete(s.sessions, tok)
			s.sessionsMu.Unlock()
		}
		sendJSON(w, http.StatusOK, map[string]bool{"locked": true})
		return

	case method == http.MethodPost && pathname == "/api/vault/entries":
		sess, err := s.requireSession(r)
		if err != nil {
			s.sendError(w, err)
			return
		}
		var body EntryInput
		if err := readJSONBody(w, r, &body); err != nil {
			s.sendError(w, err)
			return
		}
		if strings.TrimSpace(body.Title) == "" {
			s.sendError(w, NewHttpError(http.StatusBadRequest, "Entry title is required."))
			return
		}
		sess.mu.Lock()
		id := AddEntryToDB(sess.db, body)
		_, saveErr := SaveVault(s.DataDir, sess.filename, sess.db)
		payload := SerializeVault(sess.db, sess.filename)
		sess.mu.Unlock()
		if saveErr != nil {
			s.sendError(w, saveErr)
			return
		}
		sendJSON(w, http.StatusCreated, map[string]any{
			"id":    id,
			"vault": payload,
		})
		return

	case method == http.MethodPost && pathname == "/api/vault/directories":
		sess, err := s.requireSession(r)
		if err != nil {
			s.sendError(w, err)
			return
		}
		var body DirectoryInput
		if err := readJSONBody(w, r, &body); err != nil {
			s.sendError(w, err)
			return
		}
		sess.mu.Lock()
		id, addErr := AddDirectoryToDB(sess.db, body)
		var saveErr error
		var payload VaultPayload
		if addErr == nil {
			_, saveErr = SaveVault(s.DataDir, sess.filename, sess.db)
			payload = SerializeVault(sess.db, sess.filename)
		}
		sess.mu.Unlock()
		if addErr != nil {
			s.sendError(w, addErr)
			return
		}
		if saveErr != nil {
			s.sendError(w, saveErr)
			return
		}
		sendJSON(w, http.StatusCreated, map[string]any{
			"id":    id,
			"vault": payload,
		})
		return
	}

	// Dynamic directory routes: PUT/DELETE /api/vault/directories/:id
	const dirsPrefix = "/api/vault/directories/"
	if strings.HasPrefix(pathname, dirsPrefix) {
		rest := strings.TrimPrefix(pathname, dirsPrefix)
		if rest != "" && !strings.Contains(rest, "/") {
			dirID, err := url.PathUnescape(rest)
			if err != nil {
				dirID = rest
			}

			if method == http.MethodPut {
				sess, err := s.requireSession(r)
				if err != nil {
					s.sendError(w, err)
					return
				}
				var body DirectoryInput
				if err := readJSONBody(w, r, &body); err != nil {
					s.sendError(w, err)
					return
				}
				sess.mu.Lock()
				updErr := UpdateDirectoryInDB(sess.db, dirID, body)
				var saveErr error
				var payload VaultPayload
				if updErr == nil {
					_, saveErr = SaveVault(s.DataDir, sess.filename, sess.db)
					payload = SerializeVault(sess.db, sess.filename)
				}
				sess.mu.Unlock()
				if updErr != nil {
					s.sendError(w, updErr)
					return
				}
				if saveErr != nil {
					s.sendError(w, saveErr)
					return
				}
				sendJSON(w, http.StatusOK, map[string]any{"vault": payload})
				return
			}

			if method == http.MethodDelete {
				sess, err := s.requireSession(r)
				if err != nil {
					s.sendError(w, err)
					return
				}
				sess.mu.Lock()
				delErr := DeleteDirectoryFromDB(sess.db, dirID)
				var saveErr error
				var payload VaultPayload
				if delErr == nil {
					_, saveErr = SaveVault(s.DataDir, sess.filename, sess.db)
					payload = SerializeVault(sess.db, sess.filename)
				}
				sess.mu.Unlock()
				if delErr != nil {
					s.sendError(w, delErr)
					return
				}
				if saveErr != nil {
					s.sendError(w, saveErr)
					return
				}
				sendJSON(w, http.StatusOK, map[string]any{"vault": payload})
				return
			}
		}
	}

	// Dynamic entry routes: /api/vault/entries/:id and /api/vault/entries/:id/favorite
	const entriesPrefix = "/api/vault/entries/"
	if strings.HasPrefix(pathname, entriesPrefix) {
		rest := strings.TrimPrefix(pathname, entriesPrefix)

		if method == http.MethodPost && strings.HasSuffix(rest, "/favorite") {
			rawID := strings.TrimSuffix(rest, "/favorite")
			if rawID != "" && !strings.Contains(rawID, "/") {
				entryID, err := url.PathUnescape(rawID)
				if err != nil {
					entryID = rawID
				}
				sess, err := s.requireSession(r)
				if err != nil {
					s.sendError(w, err)
					return
				}
				sess.mu.Lock()
				toggleErr := ToggleFavoriteInDB(sess.db, entryID)
				var saveErr error
				var payload VaultPayload
				if toggleErr == nil {
					_, saveErr = SaveVault(s.DataDir, sess.filename, sess.db)
					payload = SerializeVault(sess.db, sess.filename)
				}
				sess.mu.Unlock()
				if toggleErr != nil {
					s.sendError(w, toggleErr)
					return
				}
				if saveErr != nil {
					s.sendError(w, saveErr)
					return
				}
				sendJSON(w, http.StatusOK, map[string]any{"vault": payload})
				return
			}
		}

		if rest != "" && !strings.Contains(rest, "/") {
			entryID, err := url.PathUnescape(rest)
			if err != nil {
				entryID = rest
			}

			if method == http.MethodPut {
				sess, err := s.requireSession(r)
				if err != nil {
					s.sendError(w, err)
					return
				}
				var body EntryInput
				if err := readJSONBody(w, r, &body); err != nil {
					s.sendError(w, err)
					return
				}
				if strings.TrimSpace(body.Title) == "" {
					s.sendError(w, NewHttpError(http.StatusBadRequest, "Entry title is required."))
					return
				}
				sess.mu.Lock()
				updErr := UpdateEntryInDB(sess.db, entryID, body)
				var saveErr error
				var payload VaultPayload
				if updErr == nil {
					_, saveErr = SaveVault(s.DataDir, sess.filename, sess.db)
					payload = SerializeVault(sess.db, sess.filename)
				}
				sess.mu.Unlock()
				if updErr != nil {
					s.sendError(w, updErr)
					return
				}
				if saveErr != nil {
					s.sendError(w, saveErr)
					return
				}
				sendJSON(w, http.StatusOK, map[string]any{"vault": payload})
				return
			}

			if method == http.MethodDelete {
				sess, err := s.requireSession(r)
				if err != nil {
					s.sendError(w, err)
					return
				}
				sess.mu.Lock()
				delErr := DeleteEntryFromDB(sess.db, entryID)
				var saveErr error
				var payload VaultPayload
				if delErr == nil {
					_, saveErr = SaveVault(s.DataDir, sess.filename, sess.db)
					payload = SerializeVault(sess.db, sess.filename)
				}
				sess.mu.Unlock()
				if delErr != nil {
					s.sendError(w, delErr)
					return
				}
				if saveErr != nil {
					s.sendError(w, saveErr)
					return
				}
				sendJSON(w, http.StatusOK, map[string]any{"vault": payload})
				return
			}
		}
	}

	s.sendError(w, NewHttpError(http.StatusNotFound, "API route not found."))
}

func (s *Server) staticFS() fs.FS {
	if s.EmbeddedDist != nil {
		return s.EmbeddedDist
	}
	if s.DistDir != "" {
		return os.DirFS(s.DistDir)
	}
	return nil
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request, pathname string) {
	fsys := s.staticFS()
	if fsys == nil {
		http.Error(w, `Frontend build not found. Run "npm run build" first.`, http.StatusNotFound)
		return
	}

	cleaned := strings.TrimPrefix(path.Clean("/"+pathname), "/")
	if cleaned == "" {
		cleaned = "index.html"
	}

	target := cleaned
	info, err := fs.Stat(fsys, target)
	if err != nil || info.IsDir() {
		if err == nil && info.IsDir() {
			if _, idxErr := fs.Stat(fsys, path.Join(target, "index.html")); idxErr == nil {
				target = path.Join(target, "index.html")
			} else {
				target = "index.html"
			}
		} else {
			// Do not return index.html for missing static files/assets (prevents MIME errors & SW cache poisoning)
			if strings.HasPrefix(target, "assets/") ||
				strings.HasPrefix(target, "icons/") ||
				path.Ext(target) != "" {
				http.NotFound(w, r)
				return
			}
			target = "index.html"
		}
	}

	data, err := fs.ReadFile(fsys, target)
	if err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`Frontend build not found. Run "npm run build" first.`))
		return
	}

	ext := strings.ToLower(path.Ext(target))
	ctype := mimeTypeForExt(ext)
	cacheControl := "no-cache"
	if strings.HasPrefix(target, "assets/") {
		cacheControl = "public, max-age=31536000, immutable"
	} else if target == "sw.js" || target == "index.html" {
		cacheControl = "no-cache, no-store, must-revalidate"
	}

	writeSecurityHeaders(w)
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Vary", "Accept-Encoding")

	payload := data
	if isCompressibleExt(ext) && len(data) > 1024 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		var gzBuf bytes.Buffer
		gz, err := gzip.NewWriterLevel(&gzBuf, gzip.BestSpeed)
		if err == nil {
			if _, werr := gz.Write(data); werr == nil && gz.Close() == nil {
				payload = gzBuf.Bytes()
				w.Header().Set("Content-Encoding", "gzip")
			}
		}
	}

	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(payload)
	}
}

func isCompressibleExt(ext string) bool {
	switch ext {
	case ".html", ".js", ".mjs", ".css", ".json", ".svg", ".webmanifest":
		return true
	default:
		return false
	}
}

func mimeTypeForExt(ext string) string {
	switch ext {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".ico":
		return "image/x-icon"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".eot":
		return "application/vnd.ms-fontobject"
	default:
		if mt := mime.TypeByExtension(ext); mt != "" {
			return mt
		}
		return "application/octet-stream"
	}
}
