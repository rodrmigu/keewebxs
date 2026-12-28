package server

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

type HttpError struct {
	Status  int
	Message string
}

func (e *HttpError) Error() string {
	return e.Message
}

func NewHttpError(status int, message string) error {
	return &HttpError{Status: status, Message: message}
}

type VaultFileInfo struct {
	Filename  string `json:"filename"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	UpdatedAt string `json:"updatedAt"`
}

type VaultMeta struct {
	Filename         string `json:"filename"`
	Name             string `json:"name"`
	Version          string `json:"version"`
	KDF              string `json:"kdf"`
	TotalEntries     int    `json:"totalEntries"`
	TotalDirectories int    `json:"totalDirectories"`
}

type DirectoryItem struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Icon     string  `json:"icon"`
	Color    string  `json:"color"`
	ParentID *string `json:"parentId"`
	IsRoot   bool    `json:"isRoot"`
}

type EntryItem struct {
	ID          string `json:"id"`
	DirectoryID string `json:"directoryId"`
	Title       string `json:"title"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	URL         string `json:"url"`
	Notes       string `json:"notes"`
	TOTP        string `json:"totp"`
	Favorite    bool   `json:"favorite"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	UpdatedAt   string `json:"updatedAt"`
}

type VaultPayload struct {
	Meta        VaultMeta       `json:"meta"`
	Directories []DirectoryItem `json:"directories"`
	Entries     []EntryItem     `json:"entries"`
}

type EntryInput struct {
	DirectoryID string `json:"directoryId"`
	Title       string `json:"title"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	URL         string `json:"url"`
	Notes       string `json:"notes"`
	Icon        string `json:"icon"`
	Favorite    bool   `json:"favorite"`
}

type DirectoryInput struct {
	Name     string  `json:"name"`
	Icon     string  `json:"icon"`
	ParentID *string `json:"parentId"`
}

var mdiToKdbxIcon = map[string]int64{
	"mdi-key-variant":             0,
	"mdi-folder-key-outline":      48,
	"mdi-folder-outline":          48,
	"mdi-bank-outline":            66,
	"mdi-bank":                    66,
	"mdi-briefcase-outline":       37,
	"mdi-server-security":         3,
	"mdi-server":                  3,
	"mdi-account-group-outline":   5,
	"mdi-shopping-outline":        27,
	"mdi-cart-outline":            27,
	"mdi-wifi-lock":               1,
	"mdi-wifi":                    1,
	"mdi-cloud-lock-outline":      8,
	"mdi-credit-card-outline":     66,
	"mdi-gamepad-variant-outline": 55,
	"mdi-shield-lock-outline":     63,
	"mdi-email-lock":              19,
	"mdi-console":                 30,
	"mdi-github":                  63,
}

var kdbxIconToMdi = map[int64]string{
	0:  "mdi-key-variant",
	1:  "mdi-web",
	3:  "mdi-server-security",
	5:  "mdi-account-group-outline",
	7:  "mdi-note-text-outline",
	8:  "mdi-cloud-lock-outline",
	19: "mdi-email-lock",
	27: "mdi-shopping-outline",
	30: "mdi-console",
	37: "mdi-briefcase-outline",
	48: "mdi-folder-key-outline",
	55: "mdi-gamepad-variant-outline",
	63: "mdi-shield-lock-outline",
	66: "mdi-bank-outline",
}

type starterFolder struct {
	Name string
	Icon int64
}

var defaultFolders = []starterFolder{
	{Name: "General", Icon: 48},
	{Name: "Banking & Finance", Icon: 66},
	{Name: "Work & Dev", Icon: 37},
	{Name: "Email & Social", Icon: 19},
	{Name: "Shopping", Icon: 27},
	{Name: "Wi-Fi & Network", Icon: 1},
}

var unsafeFilenameRe = regexp.MustCompile(`[^a-zA-Z0-9._\- ]`)

var emptyTimeTagRe = regexp.MustCompile(
	`<(SettingsChanged|DatabaseNameChanged|DatabaseDescriptionChanged|DefaultUserNameChanged|MasterKeyChanged|RecycleBinChanged|EntryTemplatesGroupChanged|CreationTime|LastModificationTime|LastAccessTime|ExpiryTime|LocationChanged)(?:\s*/>|></[A-Za-z]+>)`,
)

// decodeKdbxFallbackXML recovers from KDBX 4 files produced by kdbxweb/KeeWeb that emit
// empty time tags such as <MasterKeyChanged/>, which cause gokeepasslib's TimeWrapper to return io.EOF.
func decodeKdbxFallbackXML(db *gokeepasslib.Database) error {
	if db.Content == nil || len(db.Content.RawData) == 0 {
		return io.EOF
	}
	idx := bytes.Index(db.Content.RawData, []byte("<?xml"))
	if idx < 0 {
		idx = bytes.Index(db.Content.RawData, []byte("<KeePassFile"))
	}
	if idx < 0 {
		return io.EOF
	}
	cleaned := emptyTimeTagRe.ReplaceAll(db.Content.RawData[idx:], nil)
	inner := db.Content.InnerHeader
	raw := db.Content.RawData
	fresh := &gokeepasslib.DBContent{}
	if err := xml.NewDecoder(bytes.NewReader(cleaned)).Decode(fresh); err != nil {
		return err
	}
	fresh.InnerHeader = inner
	fresh.RawData = raw
	db.Content = fresh
	return nil
}

func EnsureDataDir(dataDir string) error {
	return os.MkdirAll(dataDir, 0o755)
}

func SanitizeKdbxFilename(rawName string) (string, error) {
	trimmed := strings.TrimSpace(rawName)
	base := filepath.Base(trimmed)
	if base == "." || base == "/" || base == "" {
		return "", NewHttpError(http.StatusBadRequest, "Please enter a valid vault filename.")
	}
	cleaned := strings.TrimSpace(unsafeFilenameRe.ReplaceAllString(base, ""))
	if cleaned == "" {
		return "", NewHttpError(http.StatusBadRequest, "Please enter a valid vault filename.")
	}
	withExt := cleaned
	if !strings.HasSuffix(strings.ToLower(cleaned), ".kdbx") {
		withExt = cleaned + ".kdbx"
	}
	if strings.EqualFold(withExt, ".kdbx") || strings.HasPrefix(withExt, ".") {
		return "", NewHttpError(http.StatusBadRequest, "Please enter a valid vault filename.")
	}
	return withExt, nil
}

func ResolveVaultPath(dataDir, filename string) (string, string, error) {
	safe, err := SanitizeKdbxFilename(filename)
	if err != nil {
		return "", "", err
	}
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return "", "", err
	}
	fullPath := filepath.Join(absDataDir, safe)
	if !strings.HasPrefix(fullPath, absDataDir+string(os.PathSeparator)) {
		return "", "", NewHttpError(http.StatusBadRequest, "Invalid vault filename.")
	}
	return safe, fullPath, nil
}

func VaultExists(dataDir, filename string) (bool, error) {
	_, fullPath, err := ResolveVaultPath(dataDir, filename)
	if err != nil {
		return false, err
	}
	_, statErr := os.Stat(fullPath)
	if statErr == nil {
		return true, nil
	}
	if errors.Is(statErr, os.ErrNotExist) {
		return false, nil
	}
	return false, statErr
}

func stripKdbxExt(name string) string {
	if strings.HasSuffix(strings.ToLower(name), ".kdbx") {
		return name[:len(name)-5]
	}
	return name
}

func ListVaults(dataDir string) ([]VaultFileInfo, error) {
	if err := EnsureDataDir(dataDir); err != nil {
		return nil, err
	}
	dirEntries, err := os.ReadDir(dataDir)
	if err != nil {
		return nil, err
	}
	vaults := make([]VaultFileInfo, 0)
	for _, de := range dirEntries {
		if de.IsDir() {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(de.Name()), ".kdbx") {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		vaults = append(vaults, VaultFileInfo{
			Filename:  de.Name(),
			Name:      stripKdbxExt(de.Name()),
			Size:      info.Size(),
			UpdatedAt: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(vaults, func(i, j int) bool {
		return strings.ToLower(vaults[i].Filename) < strings.ToLower(vaults[j].Filename)
	})
	return vaults, nil
}

func newKdbx4Database(vaultFilename, password string) *gokeepasslib.Database {
	db := gokeepasslib.NewDatabase(gokeepasslib.WithDatabaseKDBXVersion40())
	db.Credentials = gokeepasslib.NewPasswordCredentials(password)

	// Balanced local-web Argon2id params (16 MiB, 2 iterations, 1 lane)
	db.Header.FileHeaders.KdfParameters.UUID = gokeepasslib.KdfArgon2id
	db.Header.FileHeaders.KdfParameters.Memory = 16 * 1024 * 1024
	db.Header.FileHeaders.KdfParameters.Iterations = 2
	db.Header.FileHeaders.KdfParameters.Parallelism = 1

	vaultTitle := stripKdbxExt(vaultFilename)
	db.Content.Meta.Generator = "KeeWebXS"
	db.Content.Meta.DatabaseName = vaultTitle

	root := gokeepasslib.NewGroup()
	root.Name = vaultTitle
	root.IconID = 48
	db.Content.Root = gokeepasslib.NewRootData()
	db.Content.Root.Groups = []gokeepasslib.Group{root}

	return db
}

func SaveVault(dataDir, filename string, db *gokeepasslib.Database) (string, error) {
	if err := EnsureDataDir(dataDir); err != nil {
		return "", err
	}
	safe, fullPath, err := ResolveVaultPath(dataDir, filename)
	if err != nil {
		return "", err
	}

	// gokeepasslib.Encoder.Encode expects protected values to be locked on entry
	// (it unlocks then re-locks them in XML order). Because our in-memory session
	// always keeps entries unlocked, lock before Encode and unlock again after.
	if err := db.LockProtectedEntries(); err != nil {
		return "", fmt.Errorf("lock protected entries: %w", err)
	}

	var buf bytes.Buffer
	encErr := gokeepasslib.NewEncoder(&buf).Encode(db)
	// Always restore unlocked protected values in memory after Encode locks them
	_ = db.UnlockProtectedEntries()
	debug.FreeOSMemory()
	if encErr != nil {
		return "", fmt.Errorf("encode kdbx: %w", encErr)
	}

	tmpPath := fmt.Sprintf("%s.%d.tmp", fullPath, time.Now().UnixNano())
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, fullPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return safe, nil
}

func CreateVault(dataDir, filename, password string, createDefaultFolders bool) (*gokeepasslib.Database, string, error) {
	if password == "" {
		return nil, "", NewHttpError(http.StatusBadRequest, "Master password is required.")
	}
	safe, err := SanitizeKdbxFilename(filename)
	if err != nil {
		return nil, "", err
	}
	exists, err := VaultExists(dataDir, safe)
	if err != nil {
		return nil, "", err
	}
	if exists {
		return nil, "", NewHttpError(http.StatusConflict, fmt.Sprintf("A vault named %q already exists.", safe))
	}

	db := newKdbx4Database(safe, password)
	root := &db.Content.Root.Groups[0]
	if createDefaultFolders {
		for _, folder := range defaultFolders {
			g := gokeepasslib.NewGroup()
			g.Name = folder.Name
			g.IconID = folder.Icon
			root.Groups = append(root.Groups, g)
		}
	} else {
		g := gokeepasslib.NewGroup()
		g.Name = "General"
		g.IconID = 48
		root.Groups = append(root.Groups, g)
	}

	if _, err := SaveVault(dataDir, safe, db); err != nil {
		return nil, "", err
	}
	return db, safe, nil
}

func UnlockVault(dataDir, filename, password, keyFileBase64 string) (*gokeepasslib.Database, string, error) {
	safe, fullPath, err := ResolveVaultPath(dataDir, filename)
	if err != nil {
		return nil, "", err
	}
	rawBytes, err := os.ReadFile(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "", NewHttpError(http.StatusNotFound, fmt.Sprintf("Vault %q was not found.", safe))
		}
		return nil, "", err
	}

	var keyBytes []byte
	if keyFileBase64 != "" {
		decoded, decErr := base64.StdEncoding.DecodeString(keyFileBase64)
		if decErr != nil {
			return nil, "", NewHttpError(http.StatusBadRequest, "Invalid key file encoding.")
		}
		keyBytes = decoded
	}

	if password == "" && len(keyBytes) == 0 {
		return nil, "", NewHttpError(http.StatusBadRequest, "Master password or key file is required.")
	}

	var creds *gokeepasslib.DBCredentials
	switch {
	case password != "" && len(keyBytes) > 0:
		creds, err = gokeepasslib.NewPasswordAndKeyDataCredentials(password, keyBytes)
	case len(keyBytes) > 0:
		creds, err = gokeepasslib.NewKeyDataCredentials(keyBytes)
	default:
		creds = gokeepasslib.NewPasswordCredentials(password)
	}
	if err != nil {
		return nil, "", NewHttpError(http.StatusBadRequest, "Invalid key file format.")
	}

	db := gokeepasslib.NewDatabase()
	db.Credentials = creds

	err = gokeepasslib.NewDecoder(bytes.NewReader(rawBytes)).Decode(db)
	if errors.Is(err, io.EOF) && db.Content != nil && len(db.Content.RawData) > 0 {
		err = decodeKdbxFallbackXML(db)
	}
	debug.FreeOSMemory()
	if err != nil {
		var sigErr gokeepasslib.ErrInvalidSignature
		switch {
		case errors.Is(err, gokeepasslib.ErrInvalidDatabaseOrCredentials):
			return nil, "", NewHttpError(http.StatusUnauthorized, "Invalid master password or key file.")
		case errors.As(err, &sigErr), errors.Is(err, gokeepasslib.ErrCorruptedDatabase):
			return nil, "", NewHttpError(http.StatusBadRequest, fmt.Sprintf("Could not read %q: invalid or corrupted KDBX file.", safe))
		default:
			if strings.Contains(strings.ToLower(err.Error()), "credential") ||
				strings.Contains(strings.ToLower(err.Error()), "hmac") ||
				strings.Contains(strings.ToLower(err.Error()), "invalid database") {
				return nil, "", NewHttpError(http.StatusUnauthorized, "Invalid master password or key file.")
			}
			return nil, "", NewHttpError(http.StatusBadRequest, "Failed to unlock vault: "+err.Error())
		}
	}

	if err := db.UnlockProtectedEntries(); err != nil {
		return nil, "", NewHttpError(http.StatusBadRequest, "Failed to unlock protected entries.")
	}
	if db.Content == nil {
		db.Content = gokeepasslib.NewContent()
	}
	if db.Content.Root == nil {
		db.Content.Root = gokeepasslib.NewRootData()
	}
	if len(db.Content.Root.Groups) == 0 {
		root := gokeepasslib.NewGroup()
		root.Name = stripKdbxExt(safe)
		root.IconID = 48
		db.Content.Root.Groups = []gokeepasslib.Group{root}
	}

	return db, safe, nil
}

func uuidToString(u gokeepasslib.UUID) string {
	return base64.StdEncoding.EncodeToString(u[:])
}

func getRootGroup(db *gokeepasslib.Database) *gokeepasslib.Group {
	if db.Content == nil {
		db.Content = gokeepasslib.NewContent()
	}
	if db.Content.Root == nil {
		db.Content.Root = gokeepasslib.NewRootData()
	}
	if len(db.Content.Root.Groups) == 0 {
		g := gokeepasslib.NewGroup()
		g.Name = "General"
		g.IconID = 48
		db.Content.Root.Groups = []gokeepasslib.Group{g}
	}
	return &db.Content.Root.Groups[0]
}

func isRecycleBin(db *gokeepasslib.Database, g *gokeepasslib.Group) bool {
	if db.Content == nil || db.Content.Meta == nil {
		return false
	}
	rb := db.Content.Meta.RecycleBinUUID
	if rb.IsZero() {
		return false
	}
	return g.UUID.Compare(rb)
}

func getKdfLabel(db *gokeepasslib.Database) string {
	if db.Header == nil || db.Header.FileHeaders == nil || db.Header.FileHeaders.KdfParameters == nil {
		return "AES-KDF"
	}
	id := db.Header.FileHeaders.KdfParameters.UUID
	switch {
	case bytes.Equal(id, gokeepasslib.KdfArgon2id):
		return "Argon2id"
	case bytes.Equal(id, gokeepasslib.KdfArgon2):
		return "Argon2d"
	case bytes.Equal(id, gokeepasslib.KdfAES3), bytes.Equal(id, gokeepasslib.KdfAES4):
		return "AES-KDF"
	default:
		return "KDBX"
	}
}

func mapGroupIcon(iconID int64) string {
	if mdi, ok := kdbxIconToMdi[iconID]; ok {
		return mdi
	}
	return "mdi-folder-key-outline"
}

func mapEntryIcon(iconID int64) string {
	if mdi, ok := kdbxIconToMdi[iconID]; ok {
		return mdi
	}
	return "mdi-key-variant"
}

var colorPalette = []string{
	"#0284c7",
	"#4f46e5",
	"#059669",
	"#7c3aed",
	"#0d9488",
	"#d97706",
	"#ea580c",
	"#2563eb",
	"#db2777",
	"#0891b2",
}

func colorFromString(str string) string {
	if str == "" {
		str = "vault"
	}
	var hash uint32
	for _, r := range str {
		hash = hash*31 + uint32(r)
	}
	return colorPalette[int(hash)%len(colorPalette)]
}

func parseTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == ','
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		t := strings.TrimSpace(f)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func hasFavoriteTag(raw string) bool {
	for _, t := range parseTags(raw) {
		if strings.EqualFold(t, "favorite") {
			return true
		}
	}
	return false
}

func setFavoriteTag(raw string, fav bool) string {
	tags := parseTags(raw)
	filtered := make([]string, 0, len(tags)+1)
	for _, t := range tags {
		if !strings.EqualFold(t, "favorite") {
			filtered = append(filtered, t)
		}
	}
	if fav {
		filtered = append(filtered, "Favorite")
	}
	return strings.Join(filtered, ";")
}

func setEntryField(entry *gokeepasslib.Entry, key, value string, protected bool) {
	for i := range entry.Values {
		if entry.Values[i].Key == key {
			entry.Values[i].Value.Content = value
			entry.Values[i].Value.Protected = w.NewBoolWrapper(protected)
			return
		}
	}
	entry.Values = append(entry.Values, gokeepasslib.ValueData{
		Key: key,
		Value: gokeepasslib.V{
			Content:   value,
			Protected: w.NewBoolWrapper(protected),
		},
	})
}

func getEntryField(entry *gokeepasslib.Entry, key string) string {
	return entry.GetContent(key)
}

func SerializeVault(db *gokeepasslib.Database, filename string) VaultPayload {
	root := getRootGroup(db)
	directories := make([]DirectoryItem, 0)
	entries := make([]EntryItem, 0)

	includeRootAsDir := len(root.Entries) > 0 || len(root.Groups) == 0
	if includeRootAsDir {
		rootName := root.Name
		if rootName == "" {
			rootName = "General"
		}
		directories = append(directories, DirectoryItem{
			ID:       uuidToString(root.UUID),
			Name:     rootName,
			Icon:     mapGroupIcon(root.IconID),
			Color:    "primary",
			ParentID: nil,
			IsRoot:   true,
		})
	}

	extractEntries := func(g *gokeepasslib.Group) {
		dirID := uuidToString(g.UUID)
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
			modTime := time.Now().UTC()
			if e.Times.LastModificationTime != nil && !e.Times.LastModificationTime.Time.IsZero() {
				modTime = e.Times.LastModificationTime.Time
			} else if e.Times.CreationTime != nil && !e.Times.CreationTime.Time.IsZero() {
				modTime = e.Times.CreationTime.Time
			}
			entries = append(entries, EntryItem{
				ID:          uuidToString(e.UUID),
				DirectoryID: dirID,
				Title:       title,
				Username:    getEntryField(e, "UserName"),
				Password:    e.GetPassword(),
				URL:         getEntryField(e, "URL"),
				Notes:       getEntryField(e, "Notes"),
				TOTP:        totp,
				Favorite:    hasFavoriteTag(e.Tags),
				Icon:        mapEntryIcon(e.IconID),
				Color:       colorFromString(title),
				UpdatedAt:   modTime.UTC().Format("2006-01-02"),
			})
		}
	}

	var walkGroup func(g *gokeepasslib.Group, parentID *string)
	walkGroup = func(g *gokeepasslib.Group, parentID *string) {
		if isRecycleBin(db, g) {
			return
		}
		gID := uuidToString(g.UUID)
		name := g.Name
		if name == "" {
			name = "Unnamed"
		}
		directories = append(directories, DirectoryItem{
			ID:       gID,
			Name:     name,
			Icon:     mapGroupIcon(g.IconID),
			Color:    "primary",
			ParentID: parentID,
			IsRoot:   false,
		})
		extractEntries(g)
		for i := range g.Groups {
			p := gID
			walkGroup(&g.Groups[i], &p)
		}
	}

	extractEntries(root)
	for i := range root.Groups {
		walkGroup(&root.Groups[i], nil)
	}

	version := "KDBX 4.0"
	if db.Header != nil && db.Header.Signature != nil {
		version = fmt.Sprintf("KDBX %d.%d", db.Header.Signature.MajorVersion, db.Header.Signature.MinorVersion)
	}
	dbName := stripKdbxExt(filename)
	if db.Content != nil && db.Content.Meta != nil && db.Content.Meta.DatabaseName != "" {
		dbName = db.Content.Meta.DatabaseName
	}

	return VaultPayload{
		Meta: VaultMeta{
			Filename:         filename,
			Name:             dbName,
			Version:          version,
			KDF:              getKdfLabel(db),
			TotalEntries:     len(entries),
			TotalDirectories: len(directories),
		},
		Directories: directories,
		Entries:     entries,
	}
}

func findGroupByID(g *gokeepasslib.Group, id string) *gokeepasslib.Group {
	if g == nil {
		return nil
	}
	if uuidToString(g.UUID) == id {
		return g
	}
	for i := range g.Groups {
		if found := findGroupByID(&g.Groups[i], id); found != nil {
			return found
		}
	}
	return nil
}

func findEntryInGroup(g *gokeepasslib.Group, entryID string) (*gokeepasslib.Group, int) {
	if g == nil {
		return nil, -1
	}
	for i := range g.Entries {
		if uuidToString(g.Entries[i].UUID) == entryID {
			return g, i
		}
	}
	for i := range g.Groups {
		if grp, idx := findEntryInGroup(&g.Groups[i], entryID); grp != nil {
			return grp, idx
		}
	}
	return nil, -1
}

func applyEntryInput(entry *gokeepasslib.Entry, input EntryInput) {
	setEntryField(entry, "Title", strings.TrimSpace(input.Title), false)
	setEntryField(entry, "UserName", strings.TrimSpace(input.Username), false)
	setEntryField(entry, "Password", input.Password, true)
	setEntryField(entry, "URL", strings.TrimSpace(input.URL), false)
	setEntryField(entry, "Notes", input.Notes, false)
	if input.Icon != "" {
		if iconID, ok := mdiToKdbxIcon[input.Icon]; ok {
			entry.IconID = iconID
		}
	}
	entry.Tags = setFavoriteTag(entry.Tags, input.Favorite)
}

func touchEntryModTime(entry *gokeepasslib.Entry) {
	now := w.Now()
	entry.Times.LastModificationTime = &now
	entry.Times.LastAccessTime = &now
}

func AddEntryToDB(db *gokeepasslib.Database, input EntryInput) string {
	root := getRootGroup(db)
	var target *gokeepasslib.Group
	if input.DirectoryID != "" {
		target = findGroupByID(root, input.DirectoryID)
	}
	if target == nil || isRecycleBin(db, target) {
		for i := range root.Groups {
			if !isRecycleBin(db, &root.Groups[i]) {
				target = &root.Groups[i]
				break
			}
		}
		if target == nil {
			target = root
		}
	}

	entry := gokeepasslib.NewEntry()
	applyEntryInput(&entry, input)
	target.Entries = append(target.Entries, entry)
	return uuidToString(entry.UUID)
}

func UpdateEntryInDB(db *gokeepasslib.Database, entryID string, input EntryInput) error {
	root := getRootGroup(db)
	grp, idx := findEntryInGroup(root, entryID)
	if grp == nil {
		return NewHttpError(http.StatusNotFound, "Entry not found.")
	}

	entry := &grp.Entries[idx]

	// Push previous version into entry history (without nested histories)
	snapshot := entry.Clone()
	snapshot.Histories = nil
	if len(entry.Histories) == 0 {
		entry.Histories = []gokeepasslib.History{{Entries: []gokeepasslib.Entry{snapshot}}}
	} else {
		entry.Histories[0].Entries = append(entry.Histories[0].Entries, snapshot)
	}

	applyEntryInput(entry, input)
	touchEntryModTime(entry)

	if input.DirectoryID != "" && input.DirectoryID != uuidToString(grp.UUID) {
		dest := findGroupByID(root, input.DirectoryID)
		if dest != nil && !isRecycleBin(db, dest) {
			moved := grp.Entries[idx]
			grp.Entries = append(grp.Entries[:idx], grp.Entries[idx+1:]...)
			dest.Entries = append(dest.Entries, moved)
		}
	}
	return nil
}

func ToggleFavoriteInDB(db *gokeepasslib.Database, entryID string) error {
	root := getRootGroup(db)
	grp, idx := findEntryInGroup(root, entryID)
	if grp == nil {
		return NewHttpError(http.StatusNotFound, "Entry not found.")
	}
	entry := &grp.Entries[idx]
	entry.Tags = setFavoriteTag(entry.Tags, !hasFavoriteTag(entry.Tags))
	touchEntryModTime(entry)
	return nil
}

func DeleteEntryFromDB(db *gokeepasslib.Database, entryID string) error {
	root := getRootGroup(db)
	grp, idx := findEntryInGroup(root, entryID)
	if grp == nil {
		return NewHttpError(http.StatusNotFound, "Entry not found.")
	}
	grp.Entries = append(grp.Entries[:idx], grp.Entries[idx+1:]...)
	return nil
}

func AddDirectoryToDB(db *gokeepasslib.Database, input DirectoryInput) (string, error) {
	trimmed := strings.TrimSpace(input.Name)
	if trimmed == "" {
		return "", NewHttpError(http.StatusBadRequest, "Directory name is required.")
	}
	root := getRootGroup(db)
	parent := root
	if input.ParentID != nil && *input.ParentID != "" {
		if found := findGroupByID(root, *input.ParentID); found != nil && !isRecycleBin(db, found) {
			parent = found
		}
	}
	g := gokeepasslib.NewGroup()
	g.Name = trimmed
	if iconID, ok := mdiToKdbxIcon[input.Icon]; ok {
		g.IconID = iconID
	} else {
		g.IconID = 48
	}
	parent.Groups = append(parent.Groups, g)
	return uuidToString(g.UUID), nil
}

func UpdateDirectoryInDB(db *gokeepasslib.Database, dirID string, input DirectoryInput) error {
	trimmed := strings.TrimSpace(input.Name)
	if trimmed == "" {
		return NewHttpError(http.StatusBadRequest, "Directory name is required.")
	}
	root := getRootGroup(db)
	target := findGroupByID(root, dirID)
	if target == nil || isRecycleBin(db, target) {
		return NewHttpError(http.StatusNotFound, "Directory not found.")
	}
	target.Name = trimmed
	if input.Icon != "" {
		if iconID, ok := mdiToKdbxIcon[input.Icon]; ok {
			target.IconID = iconID
		}
	}
	now := w.Now()
	target.Times.LastModificationTime = &now
	return nil
}

func findGroupParentAndIndex(parent *gokeepasslib.Group, targetID string) (*gokeepasslib.Group, int) {
	if parent == nil {
		return nil, -1
	}
	for i := range parent.Groups {
		if uuidToString(parent.Groups[i].UUID) == targetID {
			return parent, i
		}
		if p, idx := findGroupParentAndIndex(&parent.Groups[i], targetID); p != nil {
			return p, idx
		}
	}
	return nil, -1
}

func DeleteDirectoryFromDB(db *gokeepasslib.Database, dirID string) error {
	root := getRootGroup(db)
	if uuidToString(root.UUID) == dirID {
		return NewHttpError(http.StatusBadRequest, "Cannot delete the root vault directory.")
	}
	parent, idx := findGroupParentAndIndex(root, dirID)
	if parent == nil || isRecycleBin(db, &parent.Groups[idx]) {
		return NewHttpError(http.StatusNotFound, "Directory not found.")
	}
	parent.Groups = append(parent.Groups[:idx], parent.Groups[idx+1:]...)
	return nil
}
