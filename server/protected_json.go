package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
	"golang.org/x/crypto/argon2"
)

const (
	protectedJSONFormat  = "keewebxs-encrypted-json"
	protectedJSONVersion = 1
	protectedJSONAAD     = "keewebxs-encrypted-json:v1"
)

type protectedJSONKDF struct {
	Algorithm   string `json:"algorithm"`
	MemoryKiB   uint32 `json:"memoryKiB"`
	Iterations  uint32 `json:"iterations"`
	Parallelism uint8  `json:"parallelism"`
	Salt        string `json:"salt"`
}

type protectedJSONCipher struct {
	Algorithm string `json:"algorithm"`
	Nonce     string `json:"nonce"`
}

type protectedJSONEnvelope struct {
	Format     string              `json:"format"`
	Version    int                 `json:"version"`
	Encrypted  bool                `json:"encrypted"`
	ExportedAt string              `json:"exportedAt"`
	KDF        protectedJSONKDF    `json:"kdf"`
	Cipher     protectedJSONCipher `json:"cipher"`
	Data       string              `json:"data"`
}

var standardKdbxFields = map[string]bool{
	"Title":    true,
	"UserName": true,
	"Password": true,
	"URL":      true,
	"Notes":    true,
	"otp":      true,
	"TOTP":     true,
}

func serializeDBToVaultWardenJSON(db *gokeepasslib.Database) ([]byte, error) {
	root := getRootGroup(db)
	folders := make([]vwFolder, 0)
	items := make([]vwItem, 0)

	appendGroupEntries := func(g *gokeepasslib.Group, folderID string) {
		for i := range g.Entries {
			e := &g.Entries[i]
			title := getEntryField(e, "Title")
			if title == "" {
				title = "Untitled"
			}
			totp := getEntryField(e, "otp")
			if totp == "" {
				totp = getEntryField(e, "TOTP")
			}
			urlStr := getEntryField(e, "URL")
			var uris []vwURI
			if urlStr != "" {
				uris = []vwURI{{URI: urlStr}}
			}

			var customFields []vwField
			for _, v := range e.Values {
				if standardKdbxFields[v.Key] || v.Key == "" {
					continue
				}
				ft := 0
				if v.Value.Protected.Bool {
					ft = 1
				}
				customFields = append(customFields, vwField{
					Name:  v.Key,
					Value: v.Value.Content,
					Type:  ft,
				})
			}

			items = append(items, vwItem{
				Type:     1,
				FolderID: folderID,
				Name:     title,
				Notes:    getEntryField(e, "Notes"),
				Favorite: hasFavoriteTag(e.Tags),
				Login: &vwLogin{
					Username: getEntryField(e, "UserName"),
					Password: e.GetPassword(),
					TOTP:     totp,
					URIs:     uris,
				},
				Fields: customFields,
			})
		}
	}

	// Entries directly in root group go under folderID "" (imported into General)
	appendGroupEntries(root, "")

	var walk func(g *gokeepasslib.Group, prefix string)
	walk = func(g *gokeepasslib.Group, prefix string) {
		if isRecycleBin(db, g) {
			return
		}
		name := g.Name
		if name == "" {
			name = "Unnamed"
		}
		fullPath := name
		if prefix != "" {
			fullPath = prefix + "/" + name
		}
		fid := uuidToString(g.UUID)
		folders = append(folders, vwFolder{
			ID:   fid,
			Name: fullPath,
		})
		appendGroupEntries(g, fid)
		for i := range g.Groups {
			walk(&g.Groups[i], fullPath)
		}
	}

	for i := range root.Groups {
		walk(&root.Groups[i], "")
	}

	exportObj := vwExport{
		Encrypted: false,
		Folders:   folders,
		Items:     items,
	}
	return json.Marshal(exportObj)
}

func ExportProtectedJSON(db *gokeepasslib.Database, filename, password string) (string, string, error) {
	if password == "" {
		return "", "", NewHttpError(http.StatusBadRequest, "Export password is required to protect the JSON file.")
	}

	plainJSON, err := serializeDBToVaultWardenJSON(db)
	if err != nil {
		return "", "", err
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", "", err
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}

	const (
		memKiB      uint32 = 16384 // 16 MiB
		iterations  uint32 = 2
		parallelism uint8  = 1
	)

	key := argon2.IDKey([]byte(password), salt, iterations, memKiB, parallelism, 32)
	debug.FreeOSMemory()

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	ciphertext := gcm.Seal(nil, nonce, plainJSON, []byte(protectedJSONAAD))

	env := protectedJSONEnvelope{
		Format:     protectedJSONFormat,
		Version:    protectedJSONVersion,
		Encrypted:  true,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		KDF: protectedJSONKDF{
			Algorithm:   "argon2id",
			MemoryKiB:   memKiB,
			Iterations:  iterations,
			Parallelism: parallelism,
			Salt:        base64.StdEncoding.EncodeToString(salt),
		},
		Cipher: protectedJSONCipher{
			Algorithm: "aes-256-gcm",
			Nonce:     base64.StdEncoding.EncodeToString(nonce),
		},
		Data: base64.StdEncoding.EncodeToString(ciphertext),
	}

	out, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return "", "", err
	}

	exportName := stripKdbxExt(filename) + "-protected.json"
	return exportName, string(out), nil
}

// IsProtectedJSON checks whether raw JSON text is a KeeWebXS Protected JSON envelope.
func IsProtectedJSON(jsonText string) bool {
	clean := strings.TrimPrefix(jsonText, "\uFEFF")
	var probe struct {
		Format    string `json:"format"`
		Encrypted bool   `json:"encrypted"`
	}
	if err := json.Unmarshal([]byte(clean), &probe); err != nil {
		return false
	}
	return probe.Format == protectedJSONFormat && probe.Encrypted
}

// DecryptProtectedJSON decrypts a KeeWebXS Protected JSON file back into plaintext VaultWarden-compatible JSON.
func DecryptProtectedJSON(jsonText, password string) (string, error) {
	if password == "" {
		return "", NewHttpError(http.StatusBadRequest, "Decryption password is required for protected JSON import.")
	}
	clean := strings.TrimPrefix(jsonText, "\uFEFF")
	var env protectedJSONEnvelope
	if err := json.Unmarshal([]byte(clean), &env); err != nil {
		return "", NewHttpError(http.StatusBadRequest, "Invalid protected JSON file.")
	}
	if env.Format != protectedJSONFormat || !env.Encrypted {
		return "", NewHttpError(http.StatusBadRequest, "Unsupported protected JSON format.")
	}
	if env.Version != protectedJSONVersion {
		return "", NewHttpError(http.StatusBadRequest, "Unsupported protected JSON version.")
	}
	if env.KDF.Algorithm != "argon2id" || env.Cipher.Algorithm != "aes-256-gcm" {
		return "", NewHttpError(http.StatusBadRequest, "Unsupported encryption parameters in protected JSON.")
	}
	if env.KDF.MemoryKiB < 1024 || env.KDF.MemoryKiB > 262144 || env.KDF.Iterations < 1 || env.KDF.Iterations > 32 || env.KDF.Parallelism < 1 || env.KDF.Parallelism > 16 {
		return "", NewHttpError(http.StatusBadRequest, "Invalid KDF parameters in protected JSON.")
	}

	salt, err := base64.StdEncoding.DecodeString(env.KDF.Salt)
	if err != nil || len(salt) < 8 {
		return "", NewHttpError(http.StatusBadRequest, "Invalid KDF salt in protected JSON.")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Cipher.Nonce)
	if err != nil || len(nonce) != 12 {
		return "", NewHttpError(http.StatusBadRequest, "Invalid cipher nonce in protected JSON.")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(env.Data)
	if err != nil || len(ciphertext) < 16 {
		return "", NewHttpError(http.StatusBadRequest, "Invalid encrypted payload in protected JSON.")
	}

	key := argon2.IDKey([]byte(password), salt, env.KDF.Iterations, env.KDF.MemoryKiB, env.KDF.Parallelism, 32)
	debug.FreeOSMemory()

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(protectedJSONAAD))
	if err != nil {
		return "", NewHttpError(http.StatusUnauthorized, "Invalid password for protected JSON file.")
	}
	return string(plain), nil
}
