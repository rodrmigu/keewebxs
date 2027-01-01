# KeeWebXS

**KeeWebXS** brings together the clean, mobile-friendly web experience inspired by **Vaultwarden** and the simplicity of **KeePass (`.kdbx`)** — a lightweight, 100% offline local-network password manager with no database server required.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/desktop-vault-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/desktop-vault-light.webp">
    <img alt="KeeWebXS Desktop Vault View" src="docs/screenshots/desktop-vault-dark.webp" width="900">
  </picture>
</p>

### Goals & Highlights
- **Simple `.kdbx` Storage:** Standard KeePass KDBX 4 (Argon2id/Argon2d) & 3.1 vault files in a plain `data/` folder — easy to back up and compatible with KeePassXC / KeePassDX.
- **Tiny Footprint:** Single ~12 MB static **Go** binary (with embedded Vue 3 + Vuetify 3 UI) and `FROM scratch` Docker image.
- **100% Offline LAN:** All icons, fonts, and the passphrase wordlist are bundled locally — no internet access or external CDNs needed.
- **Built-in Essentials:** Password & passphrase generator with global rules, folder rename/delete, smart import (`.kdbx`, VaultWarden `.json`, `.csv`), encrypted Protected JSON export/import, and optional built-in TLS 1.3.

### Mobile Experience

<p align="center">
  <table>
    <tr>
      <td align="center">
        <img src="docs/screenshots/mobile-unlock.webp" width="195" alt="Unlock Vault"><br>
        <sub><b>Unlock Vault</b></sub>
      </td>
      <td align="center">
        <img src="docs/screenshots/mobile-list.webp" width="195" alt="Vault List"><br>
        <sub><b>Vault List</b></sub>
      </td>
      <td align="center">
        <img src="docs/screenshots/mobile-detail.webp" width="195" alt="Entry Details"><br>
        <sub><b>Entry Details</b></sub>
      </td>
      <td align="center">
        <img src="docs/screenshots/mobile-generator.webp" width="195" alt="Password Generator"><br>
        <sub><b>Password Generator</b></sub>
      </td>
    </tr>
  </table>
</p>

<details>
<summary><b>More screenshots</b> (Light theme, Import & Configuration)</summary>
<br>
<p align="center">
  <table>
    <tr>
      <td align="center">
        <img src="docs/screenshots/desktop-vault-light.webp" width="420" alt="Desktop Light Theme"><br>
        <sub><b>Light Theme</b></sub>
      </td>
      <td align="center">
        <img src="docs/screenshots/desktop-config.webp" width="420" alt="Configuration & Security"><br>
        <sub><b>Configuration & Security</b></sub>
      </td>
    </tr>
    <tr>
      <td colspan="2" align="center">
        <img src="docs/screenshots/desktop-import.webp" width="420" alt="Import Vault"><br>
        <sub><b>Import (.kdbx, VaultWarden JSON, Protected JSON, CSV)</b></sub>
      </td>
    </tr>
  </table>
</p>
</details>

---

## 1. Docker Compose (Recommended)

Create a `docker-compose.yml`:

```yaml
services:
  keewebxs:
    image: rodrmigu/keewebxs:alpha
    # Or build locally:
    # build: .
    container_name: keewebxs
    restart: unless-stopped
    ports:
      - "3000:3000"
    environment:
      - PORT=3000
      - DATA_DIR=/app/data
    volumes:
      - ./data:/app/data
```

Start it:
```bash
docker compose pull && docker compose up -d
```

Open `http://<your-server-ip>:3000`. Vaults are stored in `./data`.

*(For building multi-arch images locally with Buildah, bumping versions, and publishing to GitHub and Docker Hub, see [DEPLOYMENT.md](./DEPLOYMENT.md).)*

---

## 2. Installing Locally (Without Docker — Linux & Raspberry Pi 2–5)

### Build Binaries (Requires Node.js 20+ for Vite frontend build & Go 1.24+)
```bash
npm install

# Build for current machine -> bin/keewebxs
npm run build:bin

# Cross-compile for other targets:
npm run build:linux-amd64    # Linux x86_64
npm run build:rpi-arm64      # Raspberry Pi 3 / 4 / 5 (64-bit OS, aarch64)
npm run build:rpi-armv7      # Raspberry Pi 2 / 3 / 4 (32-bit OS, armv7l)
```

### Package `.zip` Releases (Build on Dev PC → Unzip on Target)
Creates ready-to-deploy `.zip` archives in `release/` containing the single executable binary, `keewebxs.service`, and `INSTALL.txt`:
```bash
npm run package:linux-amd64
npm run package:rpi-arm64
npm run package:rpi-armv7
# Or package all three at once:
npm run package:all
```

Unzip on the target machine and enable as a `systemd` service:
```bash
unzip keewebxs-*-linux-amd64.zip -d keewebxs && cd keewebxs

sudo useradd --system --no-create-home --shell /usr/sbin/nologin keewebxs
sudo mkdir -p /opt/keewebxs /var/lib/keewebxs
sudo cp keewebxs /opt/keewebxs/keewebxs
sudo chmod 755 /opt/keewebxs/keewebxs
sudo chown -R keewebxs:keewebxs /opt/keewebxs /var/lib/keewebxs

sudo cp keewebxs.service /etc/systemd/system/keewebxs.service
sudo systemctl daemon-reload
sudo systemctl enable --now keewebxs
```

### CLI Troubleshooting Flags
```bash
./keewebxs --debug              # Verbose startup, API error & HTTP request logging
./keewebxs --no-https           # Force plain HTTP even if TLS is configured (or --https=false)
./keewebxs --https              # Use TLS 1.3 (only if TLS was previously configured in Configuration)
./keewebxs -v                   # Print version (or --version)
```

---

## 3. Reverse Proxy with Caddy (`Caddyfile`)

For automatic HTTPS (Let's Encrypt) or clean local domains, keep KeeWebXS on HTTP (the default) and put **Caddy** in front of it.

### Public / DNS-backed domain (Automatic Let's Encrypt)
```caddyfile
keewebxs.example.com {
    reverse_proxy 127.0.0.1:3000
}
```

### Local LAN domain (Caddy's internal CA)
```caddyfile
keewebxs.local {
    tls internal
    reverse_proxy 127.0.0.1:3000
}
```

*(If Caddy runs in Docker on the same network as KeeWebXS, replace `127.0.0.1:3000` with `keewebxs:3000` or your host IP/port like `192.168.1.10:3030`.)*

Reload Caddy:
```bash
sudo systemctl reload caddy
```

*(If you don't use Caddy, you can also enable built-in **Self-signed** or **Custom Certificate TLS 1.3** directly inside KeeWebXS **Configuration → Server & TLS 1.3** and restart the container or `systemctl` service.)*
