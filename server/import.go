package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
)

type ImportStats struct {
	Entries     int `json:"entries"`
	Directories int `json:"directories"`
}

func DetectImportFormat(originalFilename string) (string, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(originalFilename)))
	switch ext {
	case ".kdbx", ".json", ".csv":
		return ext[1:], nil
	default:
		label := ext
		if label == "" {
			label = "unknown"
		}
		return "", NewHttpError(
			http.StatusBadRequest,
			fmt.Sprintf("Unsupported file format %q. Only .kdbx, .json, and .csv files are supported.", label),
		)
	}
}

func ImportKdbxFile(dataDir, originalFilename, targetFilename string, fileBytes []byte) (string, error) {
	if len(fileBytes) < 12 {
		return "", NewHttpError(http.StatusBadRequest, "The uploaded file is empty or too small to be a valid .kdbx vault.")
	}
	// KeePass 2.x KDBX file signature: 03 D9 A2 9A
	if fileBytes[0] != 0x03 || fileBytes[1] != 0xd9 || fileBytes[2] != 0xa2 || fileBytes[3] != 0x9a {
		return "", NewHttpError(http.StatusBadRequest, "The uploaded file does not have a valid KDBX header signature.")
	}

	desired := targetFilename
	if strings.TrimSpace(desired) == "" {
		desired = originalFilename
	}
	safe, fullPath, err := ResolveVaultPath(dataDir, desired)
	if err != nil {
		return "", err
	}
	exists, err := VaultExists(dataDir, safe)
	if err != nil {
		return "", err
	}
	if exists {
		return "", NewHttpError(
			http.StatusConflict,
			fmt.Sprintf("A vault named %q already exists in data/. Choose a different vault name.", safe),
		)
	}

	if err := EnsureDataDir(dataDir); err != nil {
		return "", err
	}
	tmpPath := fmt.Sprintf("%s.%d.tmp", fullPath, time.Now().UnixNano())
	if err := os.WriteFile(tmpPath, fileBytes, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, fullPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return safe, nil
}

// findOrCreateFolderPath navigates or creates nested groups under root using "/" separators.
// Because Go slices reallocate when appending, this walks by index path from root each time.
func findOrCreateFolderPath(db *gokeepasslib.Database, rawPath string, stats *ImportStats) *gokeepasslib.Group {
	root := getRootGroup(db)
	normalized := strings.ReplaceAll(rawPath, "\\", "/")
	rawParts := strings.Split(normalized, "/")
	parts := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		t := strings.TrimSpace(p)
		if t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		parts = []string{"General"}
	}

	curr := root
	for _, seg := range parts {
		foundIdx := -1
		for i := range curr.Groups {
			if strings.EqualFold(curr.Groups[i].Name, seg) {
				foundIdx = i
				break
			}
		}
		if foundIdx == -1 {
			g := gokeepasslib.NewGroup()
			g.Name = seg
			g.IconID = 48
			curr.Groups = append(curr.Groups, g)
			stats.Directories++
			foundIdx = len(curr.Groups) - 1
		}
		curr = &curr.Groups[foundIdx]
	}
	return curr
}

type vwExport struct {
	Encrypted bool       `json:"encrypted"`
	Folders   []vwFolder `json:"folders"`
	Items     []vwItem   `json:"items"`
}

type vwFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type vwItem struct {
	Type     int            `json:"type"`
	FolderID string         `json:"folderId"`
	Name     string         `json:"name"`
	Notes    string         `json:"notes"`
	Favorite bool           `json:"favorite"`
	Login    *vwLogin       `json:"login"`
	Card     *vwCard        `json:"card"`
	Identity map[string]any `json:"identity"`
	Fields   []vwField      `json:"fields"`
}

type vwLogin struct {
	Username string  `json:"username"`
	Password string  `json:"password"`
	TOTP     string  `json:"totp"`
	URIs     []vwURI `json:"uris"`
}

type vwURI struct {
	URI string `json:"uri"`
}

type vwCard struct {
	CardholderName string `json:"cardholderName"`
	Brand          string `json:"brand"`
	Number         string `json:"number"`
	ExpMonth       string `json:"expMonth"`
	ExpYear        string `json:"expYear"`
	Code           string `json:"code"`
}

type vwField struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
	Type  int    `json:"type"`
}

func ImportVaultWardenJSON(dataDir, targetFilename, password, jsonText string) (*gokeepasslib.Database, string, ImportStats, error) {
	if password == "" {
		return nil, "", ImportStats{}, NewHttpError(http.StatusBadRequest, "Master password is required to encrypt the imported vault.")
	}
	safe, err := SanitizeKdbxFilename(targetFilename)
	if err != nil {
		return nil, "", ImportStats{}, err
	}
	exists, err := VaultExists(dataDir, safe)
	if err != nil {
		return nil, "", ImportStats{}, err
	}
	if exists {
		return nil, "", ImportStats{}, NewHttpError(
			http.StatusConflict,
			fmt.Sprintf("A vault named %q already exists in data/. Choose a different vault name.", safe),
		)
	}

	cleanText := strings.TrimPrefix(jsonText, "\uFEFF")

	// Validate top-level JSON and presence of "items" array
	var rawObj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleanText), &rawObj); err != nil {
		return nil, "", ImportStats{}, NewHttpError(http.StatusBadRequest, "Invalid JSON file. Could not parse VaultWarden export.")
	}
	var parsed vwExport
	if err := json.Unmarshal([]byte(cleanText), &parsed); err != nil {
		return nil, "", ImportStats{}, NewHttpError(http.StatusBadRequest, "Invalid VaultWarden JSON format.")
	}
	if parsed.Encrypted {
		return nil, "", ImportStats{}, NewHttpError(
			http.StatusBadRequest,
			"Encrypted VaultWarden JSON exports are not supported. Export as unencrypted JSON from VaultWarden first.",
		)
	}
	itemsRaw, hasItems := rawObj["items"]
	if !hasItems || len(itemsRaw) == 0 || itemsRaw[0] != '[' {
		return nil, "", ImportStats{}, NewHttpError(
			http.StatusBadRequest,
			`This JSON file does not match VaultWarden / Bitwarden format (missing "items" array).`,
		)
	}

	db := newKdbx4Database(safe, password)
	stats := ImportStats{}
	folderIDToName := make(map[string]string, len(parsed.Folders))

	for _, f := range parsed.Folders {
		if f.ID != "" && f.Name != "" {
			folderIDToName[f.ID] = f.Name
			findOrCreateFolderPath(db, f.Name, &stats)
		}
	}

	for _, item := range parsed.Items {
		folderName := ""
		if item.FolderID != "" {
			folderName = folderIDToName[item.FolderID]
		}
		targetGroup := findOrCreateFolderPath(db, folderName, &stats)

		entry := gokeepasslib.NewEntry()
		title := strings.TrimSpace(item.Name)
		if title == "" {
			title = "Untitled"
		}
		username := ""
		entryPassword := ""
		url := ""
		notesParts := make([]string, 0, 2)
		if item.Notes != "" {
			notesParts = append(notesParts, item.Notes)
		}

		switch {
		case item.Type == 1 || item.Login != nil:
			login := item.Login
			if login == nil {
				login = &vwLogin{}
			}
			username = login.Username
			entryPassword = login.Password
			if len(login.URIs) > 0 {
				url = login.URIs[0].URI
				if len(login.URIs) > 1 {
					extra := make([]string, 0, len(login.URIs)-1)
					for _, u := range login.URIs[1:] {
						if u.URI != "" {
							extra = append(extra, u.URI)
						}
					}
					if len(extra) > 0 {
						notesParts = append(notesParts, "Additional URLs:\n"+strings.Join(extra, "\n"))
					}
				}
			}
			if login.TOTP != "" {
				setEntryField(&entry, "otp", login.TOTP, true)
			}
			entry.IconID = 0

		case item.Type == 3 && item.Card != nil:
			c := item.Card
			cardLines := make([]string, 0, 5)
			if c.CardholderName != "" {
				cardLines = append(cardLines, "Cardholder: "+c.CardholderName)
			}
			if c.Brand != "" {
				cardLines = append(cardLines, "Brand: "+c.Brand)
			}
			if c.Number != "" {
				cardLines = append(cardLines, "Number: "+c.Number)
			}
			if c.ExpMonth != "" || c.ExpYear != "" {
				cardLines = append(cardLines, fmt.Sprintf("Expires: %s/%s", c.ExpMonth, c.ExpYear))
			}
			if c.Code != "" {
				cardLines = append(cardLines, "CVV: "+c.Code)
			}
			if len(cardLines) > 0 {
				notesParts = append([]string{strings.Join(cardLines, "\n")}, notesParts...)
			}
			username = c.CardholderName
			entryPassword = c.Number
			entry.IconID = 66

		case item.Type == 4 && len(item.Identity) > 0:
			idLines := make([]string, 0, len(item.Identity))
			for k, v := range item.Identity {
				if v == nil {
					continue
				}
				sv := strings.TrimSpace(fmt.Sprintf("%v", v))
				if sv != "" {
					idLines = append(idLines, fmt.Sprintf("%s: %s", k, sv))
				}
			}
			if len(idLines) > 0 {
				notesParts = append([]string{strings.Join(idLines, "\n")}, notesParts...)
			}
			if email, ok := item.Identity["email"].(string); ok && email != "" {
				username = email
			} else if uname, ok := item.Identity["username"].(string); ok {
				username = uname
			}
			entry.IconID = 5

		default:
			entry.IconID = 7
		}

		setEntryField(&entry, "Title", title, false)
		setEntryField(&entry, "UserName", username, false)
		setEntryField(&entry, "Password", entryPassword, true)
		setEntryField(&entry, "URL", url, false)
		setEntryField(&entry, "Notes", strings.Join(notesParts, "\n\n"), false)

		for _, cf := range item.Fields {
			if cf.Name == "" {
				continue
			}
			val := ""
			if cf.Value != nil {
				val = fmt.Sprintf("%v", cf.Value)
			}
			setEntryField(&entry, cf.Name, val, cf.Type == 1)
		}

		if item.Favorite {
			entry.Tags = "Favorite"
		}
		targetGroup.Entries = append(targetGroup.Entries, entry)
		stats.Entries++
	}

	if stats.Directories == 0 {
		findOrCreateFolderPath(db, "", &stats)
	}

	if _, err := SaveVault(dataDir, safe, db); err != nil {
		return nil, "", ImportStats{}, err
	}
	return db, safe, stats, nil
}

func findHeaderIndex(headers []string, aliases []string) int {
	for _, alias := range aliases {
		for idx, h := range headers {
			if h == alias {
				return idx
			}
		}
	}
	return -1
}

func parseCSVRecords(text string) ([][]string, error) {
	clean := strings.TrimPrefix(text, "\uFEFF")
	r := csv.NewReader(strings.NewReader(clean))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	var rows [][]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, NewHttpError(http.StatusBadRequest, "Could not parse CSV file: "+err.Error())
		}
		nonEmpty := false
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				nonEmpty = true
				break
			}
		}
		if nonEmpty {
			rows = append(rows, rec)
		}
	}
	return rows, nil
}

func ImportCSVFile(dataDir, targetFilename, password, csvText string) (*gokeepasslib.Database, string, ImportStats, error) {
	if password == "" {
		return nil, "", ImportStats{}, NewHttpError(http.StatusBadRequest, "Master password is required to encrypt the imported vault.")
	}
	safe, err := SanitizeKdbxFilename(targetFilename)
	if err != nil {
		return nil, "", ImportStats{}, err
	}
	exists, err := VaultExists(dataDir, safe)
	if err != nil {
		return nil, "", ImportStats{}, err
	}
	if exists {
		return nil, "", ImportStats{}, NewHttpError(
			http.StatusConflict,
			fmt.Sprintf("A vault named %q already exists in data/. Choose a different vault name.", safe),
		)
	}

	rows, err := parseCSVRecords(csvText)
	if err != nil {
		return nil, "", ImportStats{}, err
	}
	if len(rows) < 2 {
		return nil, "", ImportStats{}, NewHttpError(http.StatusBadRequest, "CSV file must contain a header row and at least one entry.")
	}

	headers := make([]string, len(rows[0]))
	for i, h := range rows[0] {
		headers[i] = strings.ToLower(strings.TrimSpace(h))
	}

	idxTitle := findHeaderIndex(headers, []string{"title", "name", "account", "service"})
	idxUsername := findHeaderIndex(headers, []string{"login_username", "username", "login name", "user", "email", "login"})
	idxPassword := findHeaderIndex(headers, []string{"login_password", "password", "pass", "secret"})
	idxURL := findHeaderIndex(headers, []string{"login_uri", "url", "web site", "website", "uri"})
	idxNotes := findHeaderIndex(headers, []string{"notes", "note", "comments", "comment", "extra"})
	idxFolder := findHeaderIndex(headers, []string{"folder", "group", "category", "grouping"})
	idxFavorite := findHeaderIndex(headers, []string{"favorite", "favourite", "fav", "starred"})
	idxTotp := findHeaderIndex(headers, []string{"login_totp", "totp", "otp"})

	if idxTitle == -1 && idxUsername == -1 && idxPassword == -1 {
		return nil, "", ImportStats{}, NewHttpError(
			http.StatusBadRequest,
			"Could not recognize CSV columns. Expected standard headers like title/name, username, password, url, notes, folder/group.",
		)
	}

	db := newKdbx4Database(safe, password)
	stats := ImportStats{}

	for i := 1; i < len(rows); i++ {
		r := rows[i]
		getCell := func(idx int) string {
			if idx >= 0 && idx < len(r) {
				return strings.TrimSpace(r[idx])
			}
			return ""
		}

		title := getCell(idxTitle)
		if title == "" {
			title = getCell(idxURL)
		}
		if title == "" {
			title = fmt.Sprintf("Entry %d", i)
		}
		username := getCell(idxUsername)
		entryPassword := getCell(idxPassword)
		url := getCell(idxURL)
		notes := ""
		if idxNotes >= 0 && idxNotes < len(r) {
			notes = r[idxNotes]
		}
		folder := getCell(idxFolder)
		// Strip KeePassXC "Root/" prefix
		if len(folder) >= 5 && strings.EqualFold(folder[:5], "root/") {
			folder = folder[5:]
		}
		favRaw := strings.ToLower(getCell(idxFavorite))
		favorite := favRaw == "1" || favRaw == "true" || favRaw == "yes"
		totp := getCell(idxTotp)

		targetGroup := findOrCreateFolderPath(db, folder, &stats)
		entry := gokeepasslib.NewEntry()
		setEntryField(&entry, "Title", title, false)
		setEntryField(&entry, "UserName", username, false)
		setEntryField(&entry, "Password", entryPassword, true)
		setEntryField(&entry, "URL", url, false)
		setEntryField(&entry, "Notes", notes, false)
		if totp != "" {
			setEntryField(&entry, "otp", totp, true)
		}
		if favorite {
			entry.Tags = "Favorite"
		}
		targetGroup.Entries = append(targetGroup.Entries, entry)
		stats.Entries++
	}

	if stats.Directories == 0 {
		findOrCreateFolderPath(db, "", &stats)
	}

	if _, err := SaveVault(dataDir, safe, db); err != nil {
		return nil, "", ImportStats{}, err
	}
	return db, safe, stats, nil
}
