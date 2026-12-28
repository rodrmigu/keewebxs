package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func doJSONReq(t *testing.T, handler http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Vault-Token", token)
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestFullVaultLifecycle(t *testing.T) {
	tmpDir := t.TempDir()
	srv := NewServer(tmpDir, "", nil)
	defer srv.Close()

	// 1. Health check
	res := doJSONReq(t, srv, http.MethodGet, "/api/health", "", nil)
	if res.Code != http.StatusOK {
		t.Fatalf("health expected 200, got %d", res.Code)
	}
	if gotVer := res.Header().Get("X-KeeWebXS-Version"); gotVer == "" || gotVer != srv.Version {
		t.Fatalf("expected X-KeeWebXS-Version=%q, got %q", srv.Version, gotVer)
	}

	// 2. Empty vaults list
	res = doJSONReq(t, srv, http.MethodGet, "/api/vaults", "", nil)
	if res.Code != http.StatusOK {
		t.Fatalf("vaults expected 200, got %d", res.Code)
	}

	// 3. Create vault
	res = doJSONReq(t, srv, http.MethodPost, "/api/vaults/create", "", map[string]any{
		"filename":             "personal",
		"password":             "SuperSecret123!",
		"createDefaultFolders": true,
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create expected 201, got %d: %s", res.Code, res.Body.String())
	}
	var createResp struct {
		Token string       `json:"token"`
		Vault VaultPayload `json:"vault"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if createResp.Token == "" || createResp.Vault.Meta.Filename != "personal.kdbx" {
		t.Fatalf("unexpected create response: %+v", createResp)
	}
	if createResp.Vault.Meta.KDF != "Argon2id" {
		t.Fatalf("expected Argon2id KDF, got %q", createResp.Vault.Meta.KDF)
	}
	if len(createResp.Vault.Directories) != 6 {
		t.Fatalf("expected 6 starter dirs, got %d", len(createResp.Vault.Directories))
	}

	token := createResp.Token
	firstDirID := createResp.Vault.Directories[0].ID

	// 4. Create nested directory
	res = doJSONReq(t, srv, http.MethodPost, "/api/vault/directories", token, map[string]any{
		"name":     "Servers",
		"icon":     "mdi-server-security",
		"parentId": firstDirID,
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create dir expected 201, got %d: %s", res.Code, res.Body.String())
	}
	var dirResp struct {
		ID    string       `json:"id"`
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &dirResp)
	if dirResp.ID == "" {
		t.Fatalf("expected new directory ID")
	}

	// 5. Add entry
	res = doJSONReq(t, srv, http.MethodPost, "/api/vault/entries", token, map[string]any{
		"title":       "GitHub",
		"directoryId": dirResp.ID,
		"username":    "rodrigo",
		"password":    "P@ssw0rd99!",
		"url":         "https://github.com",
		"notes":       "2FA enabled",
		"favorite":    false,
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("add entry expected 201, got %d: %s", res.Code, res.Body.String())
	}
	var addEntryResp struct {
		ID    string       `json:"id"`
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &addEntryResp)
	if addEntryResp.ID == "" || len(addEntryResp.Vault.Entries) != 1 {
		t.Fatalf("unexpected add entry response: %+v", addEntryResp)
	}
	entryID := addEntryResp.ID

	// 6. Toggle favorite
	res = doJSONReq(t, srv, http.MethodPost, "/api/vault/entries/"+url.PathEscape(entryID)+"/favorite", token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("toggle favorite expected 200, got %d: %s", res.Code, res.Body.String())
	}

	// 7. Update entry (also verifies URL-escaped base64 UUID containing / or +)
	res = doJSONReq(t, srv, http.MethodPut, "/api/vault/entries/"+url.PathEscape(entryID), token, map[string]any{
		"title":       "GitHub Enterprise",
		"directoryId": firstDirID,
		"username":    "rodrigo@example.com",
		"password":    "NewP@ssw0rd100!",
		"url":         "https://github.com",
		"notes":       "Updated note",
		"favorite":    true,
	})
	if res.Code != http.StatusOK {
		t.Fatalf("update entry expected 200, got %d: %s", res.Code, res.Body.String())
	}

	// 8. Lock vault
	res = doJSONReq(t, srv, http.MethodPost, "/api/vault/lock", token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("lock expected 200, got %d", res.Code)
	}

	// Token should now be rejected
	res = doJSONReq(t, srv, http.MethodGet, "/api/vault", token, nil)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after lock, got %d", res.Code)
	}

	// 9. Wrong password -> 401
	res = doJSONReq(t, srv, http.MethodPost, "/api/vaults/unlock", "", map[string]any{
		"filename": "personal.kdbx",
		"password": "WrongPassword",
	})
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password expected 401, got %d: %s", res.Code, res.Body.String())
	}

	// 10. Right password -> verify persisted changes
	res = doJSONReq(t, srv, http.MethodPost, "/api/vaults/unlock", "", map[string]any{
		"filename": "personal.kdbx",
		"password": "SuperSecret123!",
	})
	if res.Code != http.StatusOK {
		t.Fatalf("unlock expected 200, got %d: %s", res.Code, res.Body.String())
	}
	var unlockResp struct {
		Token string       `json:"token"`
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &unlockResp)
	if len(unlockResp.Vault.Entries) != 1 {
		t.Fatalf("expected 1 persisted entry, got %d", len(unlockResp.Vault.Entries))
	}
	got := unlockResp.Vault.Entries[0]
	if got.Title != "GitHub Enterprise" || got.Password != "NewP@ssw0rd100!" || !got.Favorite || got.DirectoryID != firstDirID {
		t.Fatalf("persisted entry mismatch: %+v", got)
	}

	// 11. Delete entry
	res = doJSONReq(t, srv, http.MethodDelete, "/api/vault/entries/"+url.PathEscape(entryID), unlockResp.Token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("delete expected 200, got %d: %s", res.Code, res.Body.String())
	}
}

func TestImports(t *testing.T) {
	tmpDir := t.TempDir()
	srv := NewServer(tmpDir, "", nil)
	defer srv.Close()

	// 1. VaultWarden JSON import
	vwJSON := `{
		"encrypted": false,
		"folders": [{"id": "f1", "name": "Work/Infra"}],
		"items": [
			{
				"type": 1,
				"folderId": "f1",
				"name": "Proxmox",
				"favorite": true,
				"notes": "Main node",
				"login": {
					"username": "root",
					"password": "SecretPassword!1",
					"totp": "otpauth://totp/Proxmox?secret=JBSWY3DPEHPK3PXP",
					"uris": [{"uri": "https://pve.local:8006"}, {"uri": "https://pve2.local:8006"}]
				},
				"fields": [{"name": "APIKey", "value": "xyz", "type": 1}]
			}
		]
	}`
	res := doJSONReq(t, srv, http.MethodPost, "/api/vaults/import", "", map[string]any{
		"originalFilename": "vaultwarden.json",
		"targetFilename":   "vw-imported.kdbx",
		"password":         "ImportPass123!",
		"contentBase64":    base64.StdEncoding.EncodeToString([]byte(vwJSON)),
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("json import expected 201, got %d: %s", res.Code, res.Body.String())
	}
	var jsonResp struct {
		Format string       `json:"format"`
		Stats  ImportStats  `json:"stats"`
		Vault  VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &jsonResp)
	if jsonResp.Stats.Entries != 1 || jsonResp.Stats.Directories != 2 {
		t.Fatalf("unexpected json import stats: %+v", jsonResp.Stats)
	}
	if jsonResp.Vault.Entries[0].TOTP == "" || !jsonResp.Vault.Entries[0].Favorite {
		t.Fatalf("missing TOTP or favorite in imported entry: %+v", jsonResp.Vault.Entries[0])
	}

	// 2. CSV import
	csvData := "Group,Title,Username,Password,URL,Notes,Favorite\nRoot/Banking,MyBank,alice,BankPass123!,https://bank.local,\"Line 1\nLine 2\",true\n"
	res = doJSONReq(t, srv, http.MethodPost, "/api/vaults/import", "", map[string]any{
		"originalFilename": "keepass.csv",
		"targetFilename":   "csv-imported.kdbx",
		"password":         "CsvPass123!",
		"contentBase64":    base64.StdEncoding.EncodeToString([]byte(csvData)),
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("csv import expected 201, got %d: %s", res.Code, res.Body.String())
	}

	// 3. Raw .kdbx import
	fakeKdbx := []byte{0x03, 0xd9, 0xa2, 0x9a, 0x67, 0xfb, 0x4b, 0xb5, 0x00, 0x00, 0x04, 0x00, 0x00, 0x00}
	res = doJSONReq(t, srv, http.MethodPost, "/api/vaults/import", "", map[string]any{
		"originalFilename": "rodrigo.kdbx",
		"targetFilename":   "rodrigo.kdbx",
		"contentBase64":    base64.StdEncoding.EncodeToString(fakeKdbx),
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("kdbx import expected 201, got %d: %s", res.Code, res.Body.String())
	}
}

func TestProtectedJSONAndTLSConfig(t *testing.T) {
	tmpDir := t.TempDir()
	srv := NewServer(tmpDir, "", nil)
	srv.Version = "1.2.3"
	defer srv.Close()

	// Create a vault and add nested folder + entry
	createRes := doJSONReq(t, srv, http.MethodPost, "/api/vaults/create", "", map[string]any{
		"filename":             "export-src",
		"password":             "VaultPass123!",
		"createDefaultFolders": true,
	})
	if createRes.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", createRes.Code, createRes.Body.String())
	}
	var created struct {
		Token string       `json:"token"`
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(createRes.Body.Bytes(), &created)

	addRes := doJSONReq(t, srv, http.MethodPost, "/api/vault/entries", created.Token, map[string]any{
		"title":       "ProtectedEntry",
		"directoryId": created.Vault.Directories[1].ID,
		"username":    "alice@example.com",
		"password":    "UltraSecret!99",
		"url":         "https://bank.local",
		"notes":       "Backup note",
		"favorite":    true,
	})
	if addRes.Code != http.StatusCreated {
		t.Fatalf("add entry failed: %d", addRes.Code)
	}

	// Export protected JSON
	expRes := doJSONReq(t, srv, http.MethodPost, "/api/vault/export/json", created.Token, map[string]any{
		"password": "ExportPass!42",
	})
	if expRes.Code != http.StatusOK {
		t.Fatalf("export expected 200, got %d: %s", expRes.Code, expRes.Body.String())
	}
	var expData struct {
		Filename string `json:"filename"`
		Content  string `json:"content"`
	}
	_ = json.Unmarshal(expRes.Body.Bytes(), &expData)
	if expData.Filename != "export-src-protected.json" || !IsProtectedJSON(expData.Content) {
		t.Fatalf("unexpected export response: %s", expData.Filename)
	}

	// Wrong password on import -> 401
	badImp := doJSONReq(t, srv, http.MethodPost, "/api/vaults/import", "", map[string]any{
		"originalFilename": expData.Filename,
		"targetFilename":   "reimported",
		"exportPassword":   "WrongExportPass",
		"password":         "NewMasterPass123!",
		"contentBase64":    base64.StdEncoding.EncodeToString([]byte(expData.Content)),
	})
	if badImp.Code != http.StatusUnauthorized {
		t.Fatalf("wrong export password expected 401, got %d: %s", badImp.Code, badImp.Body.String())
	}

	// Right password on import -> 201 and entry preserved
	okImp := doJSONReq(t, srv, http.MethodPost, "/api/vaults/import", "", map[string]any{
		"originalFilename": expData.Filename,
		"targetFilename":   "reimported",
		"exportPassword":   "ExportPass!42",
		"password":         "NewMasterPass123!",
		"contentBase64":    base64.StdEncoding.EncodeToString([]byte(expData.Content)),
	})
	if okImp.Code != http.StatusCreated {
		t.Fatalf("protected json import expected 201, got %d: %s", okImp.Code, okImp.Body.String())
	}
	var impResp struct {
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(okImp.Body.Bytes(), &impResp)
	if len(impResp.Vault.Entries) != 1 || impResp.Vault.Entries[0].Password != "UltraSecret!99" || !impResp.Vault.Entries[0].Favorite {
		t.Fatalf("imported entry mismatch: %+v", impResp.Vault.Entries)
	}

	// TLS config GET/PUT + self-signed cert generation
	putTLS := doJSONReq(t, srv, http.MethodPut, "/api/server/config", created.Token, map[string]any{
		"tls": map[string]any{
			"mode":  "self-signed",
			"hosts": "192.168.1.50,keewebxs.local",
		},
	})
	if putTLS.Code != http.StatusOK {
		t.Fatalf("PUT /api/server/config expected 200, got %d: %s", putTLS.Code, putTLS.Body.String())
	}
	var tlsResp struct {
		TLS             TLSConfigSettings `json:"tls"`
		ActiveTLSMode   string            `json:"activeTlsMode"`
		RestartRequired bool              `json:"restartRequired"`
	}
	_ = json.Unmarshal(putTLS.Body.Bytes(), &tlsResp)
	if tlsResp.TLS.Mode != "self-signed" || tlsResp.ActiveTLSMode != "none" || !tlsResp.RestartRequired {
		t.Fatalf("unexpected TLS config response: %+v", tlsResp)
	}

	certPath, keyPath, activeMode, err := ResolveTLSFiles(tmpDir, tlsResp.TLS)
	if err != nil || activeMode != "self-signed" || certPath == "" || keyPath == "" {
		t.Fatalf("ResolveTLSFiles failed: mode=%s err=%v", activeMode, err)
	}
}

func TestDirectoryRenameAndRecursiveDelete(t *testing.T) {
	tmpDir := t.TempDir()
	srv := NewServer(tmpDir, "", nil)
	defer srv.Close()

	createRes := doJSONReq(t, srv, http.MethodPost, "/api/vaults/create", "", map[string]any{
		"filename":             "dir-ops",
		"password":             "VaultPass123!",
		"createDefaultFolders": true,
	})
	if createRes.Code != http.StatusCreated {
		t.Fatalf("create failed: %d", createRes.Code)
	}
	var created struct {
		Token string       `json:"token"`
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(createRes.Body.Bytes(), &created)
	token := created.Token
	targetDir := created.Vault.Directories[1] // Banking & Finance

	// Add a subfolder under targetDir
	subRes := doJSONReq(t, srv, http.MethodPost, "/api/vault/directories", token, map[string]any{
		"name":     "Cards",
		"icon":     "mdi-credit-card-outline",
		"parentId": targetDir.ID,
	})
	if subRes.Code != http.StatusCreated {
		t.Fatalf("add subfolder failed: %d %s", subRes.Code, subRes.Body.String())
	}
	var subResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(subRes.Body.Bytes(), &subResp)

	// Add entries in targetDir, subfolder, and another folder (that should survive)
	doJSONReq(t, srv, http.MethodPost, "/api/vault/entries", token, map[string]any{
		"title": "ParentEntry", "directoryId": targetDir.ID, "password": "P1",
	})
	doJSONReq(t, srv, http.MethodPost, "/api/vault/entries", token, map[string]any{
		"title": "ChildEntry", "directoryId": subResp.ID, "password": "P2",
	})
	doJSONReq(t, srv, http.MethodPost, "/api/vault/entries", token, map[string]any{
		"title": "KeeperEntry", "directoryId": created.Vault.Directories[0].ID, "password": "P3",
	})

	// Rename targetDir
	renRes := doJSONReq(t, srv, http.MethodPut, "/api/vault/directories/"+url.PathEscape(targetDir.ID), token, map[string]any{
		"name": "Personal Finance",
		"icon": "mdi-bank-outline",
	})
	if renRes.Code != http.StatusOK {
		t.Fatalf("rename expected 200, got %d: %s", renRes.Code, renRes.Body.String())
	}
	var renResp struct {
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(renRes.Body.Bytes(), &renResp)
	foundRenamed := false
	for _, d := range renResp.Vault.Directories {
		if d.ID == targetDir.ID && d.Name == "Personal Finance" {
			foundRenamed = true
		}
	}
	if !foundRenamed {
		t.Fatalf("renamed directory not found in response")
	}

	// Delete targetDir -> must delete targetDir, subfolder "Cards", and both entries inside them
	delRes := doJSONReq(t, srv, http.MethodDelete, "/api/vault/directories/"+url.PathEscape(targetDir.ID), token, nil)
	if delRes.Code != http.StatusOK {
		t.Fatalf("delete dir expected 200, got %d: %s", delRes.Code, delRes.Body.String())
	}
	var delResp struct {
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(delRes.Body.Bytes(), &delResp)
	if len(delResp.Vault.Entries) != 1 || delResp.Vault.Entries[0].Title != "KeeperEntry" {
		t.Fatalf("expected only KeeperEntry remaining, got %+v", delResp.Vault.Entries)
	}
	for _, d := range delResp.Vault.Directories {
		if d.ID == targetDir.ID || d.ID == subResp.ID {
			t.Fatalf("deleted directory still present: %+v", d)
		}
	}

	// Re-unlock from disk to verify persistence
	unlockRes := doJSONReq(t, srv, http.MethodPost, "/api/vaults/unlock", "", map[string]any{
		"filename": "dir-ops.kdbx",
		"password": "VaultPass123!",
	})
	if unlockRes.Code != http.StatusOK {
		t.Fatalf("re-unlock failed: %d", unlockRes.Code)
	}
	var reUnlocked struct {
		Vault VaultPayload `json:"vault"`
	}
	_ = json.Unmarshal(unlockRes.Body.Bytes(), &reUnlocked)
	if len(reUnlocked.Vault.Entries) != 1 || reUnlocked.Vault.Entries[0].Title != "KeeperEntry" {
		t.Fatalf("expected persisted 1 entry after re-unlock, got %+v", reUnlocked.Vault.Entries)
	}
}
