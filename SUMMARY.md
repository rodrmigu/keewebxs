# KeeWebXS — Project Summary

**KeeWebXS** is a lightweight, local-network, smartphone-focused **KeePass (`.kdbx`)** web password manager built with **Vue 3**, **Vuetify 3**, **Vite 6**, and a single static **Go** backend.

Designed to run completely offline on a local network (no external CDNs, fonts, or internet access required) with a minimal Docker (`FROM scratch`) or bare-metal footprint — including **Raspberry Pi 2–5** support.

---

## Tech Stack & Design

- **Frontend (Build-Time Only):** Vue 3 (Composition API with `<script setup>`), Vuetify 3 (`vite-plugin-vuetify`), Material Design Icons (`@mdi/font`), Vite 6 — all styles, icons, scripts, PWA assets, and offline passphrase wordlist bundled locally into `dist/` and embedded into the Go binary.
- **Backend (Go):** Standard-library `net/http` server (`server/` + `cmd/keewebxs`) using `github.com/tobischo/gokeepasslib/v3` (native Argon2id/Argon2d & AES-KDF) and gzip compression. Compiles to a single ~12 MB static binary with `dist/` embedded (`-tags embed_dist`) and a built-in `-healthcheck` flag for `FROM scratch` Docker images. Cross-compiles natively for `linux/amd64`, `linux/arm64` (Raspberry Pi 3/4/5 64-bit), and `linux/arm/v7` (Raspberry Pi 2/3/4 32-bit).
- **KDBX Compatibility:** Full KDBX 4 (Argon2id/Argon2d) and KDBX 3.1 (AES-KDF) read/write support over plain HTTP on LAN without browser `crypto.subtle` restrictions.
- **Storage:** `.kdbx` vault files are stored in `data/` (`/app/data` in Docker, `/var/lib/keewebxs` in `systemd`) with atomic writes (temp file + rename).
- **Deployment:**
  - Multi-stage `Dockerfile` (`frontend` → `builder` → `FROM scratch`), `docker-compose.yml`, and `.github/workflows/docker.yml` natively cross-compiling multi-arch (`linux/amd64`, `linux/arm64`, `linux/arm/v7`) images without QEMU.
  - Ready-to-use `systemd` (`systemctl`) daemon unit file in `deploy/keewebxs.service` and `.zip` packager in `scripts/package.sh` for running locally without Docker.

---

## Consistent Pages & Startup Flow

All entry screens share `VaultPageShell.vue` for a unified mobile-first layout and navigation:

### Startup Routing Logic
1. **No `.kdbx` in `data/`:** Opens the **Open Page** empty state with **Create New Vault** and **Import** options.
2. **Last opened `.kdbx` exists:** Opens the **Unlock Page** directly for that vault.
3. **No last opened vault, exactly 1 `.kdbx` in `data/`:** Opens the **Unlock Page** directly for that vault.
4. **No last opened vault, multiple `.kdbx` files in `data/`:** Opens the **Open Page** vault chooser.

### Entry Pages
- **Open Page (`OpenVaultPage.vue`):** Lists available `.kdbx` vaults in `data/` (size, modified date, *Last* badge, rescan button) or shows the empty-state onboarding screen, with consistent **Create New** and **Import** actions.
- **Unlock Page (`UnlockVaultPage.vue`):** Unlocks the selected `.kdbx` with Master Password + optional Key File, and provides direct links to **Open Other** (when multiple vaults exist), **Create New**, and **Import**.
- **Create Page (`CreateVaultPage.vue`):** Creates a new encrypted KDBX 4 (Argon2id) `.kdbx` file in `data/` with password generator, strength meter, duplicate-name check, and optional starter folders, then unlocks immediately.
- **Import Page (`ImportVaultPage.vue`):** Accepts only `.kdbx`, `.json`, and `.csv`, strictly determined by file extension:
  - **`.kdbx`:** Validates KDBX signature, copies the file into `data/`, and routes to the **Unlock Page**.
  - **`.json` (VaultWarden / Bitwarden or KeeWebXS Protected JSON):** Imports unencrypted VaultWarden/Bitwarden JSON exports (folders with nested `/` paths, logins, cards, secure notes, identities, custom fields, favorites, TOTP) or decrypts **KeeWebXS Protected JSON** exports (Argon2id + AES-256-GCM) into a new encrypted `.kdbx`.
  - **`.csv`:** RFC-4180 CSV parser supporting VaultWarden, KeePass/KeePassXC, Chrome/Firefox, and generic CSV schemas into a new encrypted `.kdbx`.

---

## Unlocked Vault Features

### 1. Collapsible Left Panel (`DirectoryDrawer.vue`)
- Mobile-friendly `v-navigation-drawer` displaying the active `.kdbx` filename, quick views (*All Passwords*, *Favorites*), arbitrary-depth nested directory tree with rolled-up entry counts, **New Directory** (`AddDirectoryDialog.vue`), and per-folder **Rename** (`EditDirectoryDialog.vue`) and **Delete** (`DeleteDirectoryDialog.vue` — permanently deletes the folder, nested subfolders, and all entries inside it after confirmation).
- Bottom-pinned **Password Generator** (`PasswordGeneratorDialog.vue`), **Configuration** (`ConfigDialog.vue`), and **Lock Vault** actions:
  - **Password Generator:** Password & offline Passphrase modes, length (`5–128`), character sets (`A-Z`, `a-z`, `0-9`, `!@#$%^&*`), minimum numbers & special characters, avoid ambiguous characters, passphrase word count/separator/capitalization/number options, color-coded preview with regenerate & copy, and global rule persistence shared with all quick-generate (`mdi-auto-fix`) buttons
  - Dark / Light theme toggle (`vaultDark` / `vaultLight`, persisted locally)
  - Auto-collapse directories panel toggle
  - Password strength badge visibility toggle
  - Real **Auto-lock** inactivity timer and **Clipboard Auto-clear** timer
  - **Export Protected JSON:** Exports the unlocked vault to an Argon2id + AES-256-GCM encrypted JSON file that can be imported back on the Import page
  - **Optional Server TLS 1.3 Configuration:** Choose between HTTP (default, for Caddy/reverse proxies), auto-generated Self-signed TLS 1.3, or Custom Certificate TLS 1.3 (saved to `data/.keewebxs-server.json`, applied on container/`systemctl` restart)
  - Live vault info (filename, KDBX version, KDF algorithm, directory & entry counts, app version)
  - App version displayed at the bottom of the drawer and entry pages (wired for GitHub `v*` tags)

### 2. Right Side Panel (`PasswordList.vue`)
- Live search across title, username, URL, and notes within the selected directory (including nested subdirectories).
- Touch-friendly entry cards with one-tap **Copy Username** and **Copy Password** buttons.
- Fullscreen mobile **Entry Detail Viewer** (`PasswordDetailDialog.vue`) with password reveal, strength meter, clickable URL, notes, favorite toggle, edit, and delete with confirmation.
- Fullscreen mobile **Add / Edit Entry Form** (`EntryFormDialog.vue`) with CSPRNG strong password generator (`crypto.getRandomValues`) and real-time strength bar.
- Every create, update, favorite toggle, delete, and directory mutation immediately saves back to the `.kdbx` file on disk.

---

## Local REST API

| Endpoint | Description |
| --- | --- |
| `GET /api/health` | Container/server health check, version & active TLS mode |
| `GET /api/server/config` | Read saved & active server TLS 1.3 configuration (`X-Vault-Token`) |
| `PUT /api/server/config` | Save server TLS 1.3 configuration to `data/.keewebxs-server.json` |
| `GET /api/vaults` | List `.kdbx` files in `data/` |
| `POST /api/vaults/create` | Create new KDBX 4 vault in `data/` & start session |
| `POST /api/vaults/unlock` | Unlock `.kdbx` with password (+ optional key file) |
| `POST /api/vaults/import` | Import `.kdbx`, VaultWarden `.json`, KeeWebXS Protected `.json`, or `.csv` |
| `GET /api/vault` | Fetch serialized active vault (`X-Vault-Token`) |
| `POST /api/vault/export/json` | Export unlocked vault to Argon2id + AES-256-GCM Protected JSON |
| `POST /api/vault/lock` | Lock vault & destroy in-memory session |
| `POST /api/vault/entries` | Add entry & save `.kdbx` |
| `PUT /api/vault/entries/:id` | Update entry & save `.kdbx` |
| `POST /api/vault/entries/:id/favorite` | Toggle favorite tag & save `.kdbx` |
| `DELETE /api/vault/entries/:id` | Delete entry & save `.kdbx` |
| `POST /api/vault/directories` | Create directory/subdirectory & save `.kdbx` |
| `PUT /api/vault/directories/:id` | Rename directory / update icon & save `.kdbx` |
| `DELETE /api/vault/directories/:id` | Permanently delete directory, nested subfolders & entries, & save `.kdbx` |

---

## Project Structure

```text
keewebxs/
├── Dockerfile                           # Multi-stage Go scratch build (~12 MB)
├── docker-compose.yml                   # Compose config
├── .dockerignore
├── .gitignore
├── .github/workflows/docker.yml         # Native multi-arch (amd64, arm64, arm/v7) Docker Hub CI/CD
├── README.md                            # Concise guide: Docker Compose, Local/RPi, systemd & Caddyfile
├── DEPLOYMENT.md                        # Docker Hub & GitHub Actions deployment reference
├── SUMMARY.md                           # This file
├── go.mod / go.sum                      # Go module (gokeepasslib/v3)
├── embed_dist.go / embed_disk.go        # Build-tag embedded vs disk frontend serving
├── package.json                         # Frontend Vite devDependencies & Go build/package scripts
├── vite.config.js
├── index.html
├── public/                              # Local PWA manifest, Service Worker & icons
├── data/                                # Local .kdbx vaults (Docker volume)
├── deploy/
│   └── keewebxs.service                 # systemd unit for Go single-binary daemon
├── scripts/
│   └── package.sh                       # Builds self-contained .zip packages for Linux & Raspberry Pi
├── cmd/keewebxs/
│   └── main.go                          # Go CLI entry point (--https, --no-https, --debug, -healthcheck, -version)
├── server/
│   ├── server.go                        # Go HTTP/HTTPS server, API routes, gzip, session manager, static serving
│   ├── kdbx.go                          # KDBX 3/4 read, write, Argon2id, CRUD, atomic save
│   ├── import.go                        # .kdbx copy, VaultWarden JSON & CSV importers
│   ├── protected_json.go                # Argon2id + AES-256-GCM Protected JSON export & decrypt
│   ├── tlsconfig.go                     # Optional TLS 1.3 config & self-signed ECDSA cert generator
│   └── server_test.go                   # Go API, importer, Protected JSON, TLS & directory unit tests
└── src/
    ├── main.js
    ├── style.css
    ├── App.vue                          # Startup routing, auth pages, vault UI & security timers
    ├── api/vaultApi.js                  # Backend API client
    ├── utils/password.js                # CSPRNG password/passphrase generator, global rules & strength
    ├── utils/wordlist.js                # Local offline English wordlist for passphrases
    ├── plugins/vuetify.js               # Local Vuetify themes (vaultDark / vaultLight)
    └── components/
        ├── VaultPageShell.vue           # Shared chrome for Open/Unlock/Create/Import pages
        ├── OpenVaultPage.vue            # Vault chooser / empty-state landing page
        ├── UnlockVaultPage.vue          # Master password + optional key file unlock page
        ├── CreateVaultPage.vue          # New KDBX 4 vault creation page
        ├── ImportVaultPage.vue          # .kdbx / VaultWarden .json / Protected .json / .csv import page
        ├── DirectoryDrawer.vue          # Arbitrary-depth directory tree + Generator + Config + Lock
        ├── PasswordList.vue             # Search & quick-copy password cards
        ├── PasswordDetailDialog.vue     # Detail viewer with reveal, copy, favorite, edit, delete
        ├── EntryFormDialog.vue          # Add/Edit password form with generator
        ├── PasswordGeneratorDialog.vue  # Configurable Password & Passphrase generator modal
        ├── AddDirectoryDialog.vue       # Create top-level or nested directory
        ├── EditDirectoryDialog.vue      # Rename folder & change icon
        ├── DeleteDirectoryDialog.vue    # Confirm recursive folder + entries deletion
        └── ConfigDialog.vue             # Theme, auto-lock, clipboard clear, Protected JSON export & TLS 1.3
```

---

## Getting Started

### Docker Compose (Recommended)
```bash
docker compose up -d --build
```
Open `http://<your-local-ip>:3000`. Vaults are persisted in `./data`.

### Local Development
```bash
npm install

# Terminal 1: Go backend API server (port 3000)
npm run dev:server

# Terminal 2: Vite dev server (port 5173, proxies /api to port 3000)
npm run dev
```

### Local Production / Raspberry Pi 2–5 / `systemd`
```bash
npm install
npm run build:bin          # Current host -> bin/keewebxs
npm run build:linux-amd64  # Linux x86_64 -> bin/keewebxs-linux-amd64
npm run build:rpi-arm64    # Raspberry Pi 3/4/5 (64-bit OS) -> bin/keewebxs-linux-arm64
npm run build:rpi-armv7    # Raspberry Pi 2/3/4 (32-bit OS) -> bin/keewebxs-linux-armv7
npm run package:all        # Build self-contained .zip releases in release/
```
See `README.md` and `deploy/keewebxs.service` for installing as a `systemctl` daemon without Docker.

---

## Potential Next Steps

- **TOTP / 2FA Code Generation:** Display live 6-digit TOTP codes for entries with `otp` fields (including imported VaultWarden TOTP secrets).
- **Raw `.kdbx` Backup Download:** Download the raw `.kdbx` database file directly from Configuration.
- **Directory Move:** Move existing folders under another parent directory.
- **Change Master Password:** Re-encrypt an unlocked `.kdbx` with a new master password or key file.
