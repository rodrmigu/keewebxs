# KeeWebXS — Versioning, Buildah Multi-Arch & Release Guide

This guide covers KeeWebXS's single-source versioning, local Buildah multi-architecture builds (`linux/amd64` + `linux/arm64`, zero QEMU), Docker Compose deployment, and manual GitHub / Docker Hub releases.

- **GitHub:** `https://github.com/rodrmigu/keewebxs`
- **Docker Hub:** `docker.io/rodrmigu/keewebxs`

---

## 1. Single-Source Versioning

The root `VERSION` file is the single source of truth for the Go binary (`version.go` via `//go:embed VERSION`), the Vite frontend, `package.json`, `package-lock.json`, `index.html`, and OCI container labels.

```bash
make version                   # Print current VERSION
make check-version             # Verify all files match VERSION
make bump V=0.1.0-alpha.2      # Validate SemVer and sync VERSION + all files
```

Allowed SemVer formats: `X.Y.Z`, `X.Y.Z-alpha.N`, `X.Y.Z-beta.N` (a leading `v` is stripped automatically).

---

## 2. Building Locally (Binary & Container Images)

```bash
# Run Go tests
make test

# Build frontend + static Go binary -> bin/keewebxs and verify --version
make build

# Build local single-arch Buildah image (localhost/keewebxs:<version> and :test)
make build-image

# Build multi-arch OCI image index (linux/amd64 + linux/arm64, zero QEMU)
make build-multiarch

# Stream localhost/keewebxs:test directly to server over SSH into Docker
make test-server
```

> **Note for `debian` Incus LXC:** The `Makefile` defaults to `BUILDAH_ISOLATION=chroot`, which avoids `mount proc` errors inside unprivileged containers.

---

## 3. Running with Docker Compose

Ensure `./data` exists and is writable by UID `1000` (the non-root container user):

```bash
mkdir -p data
sudo chown -R 1000:1000 data
docker compose pull && docker compose up -d
```

By default, `docker-compose.yml` pulls `rodrmigu/keewebxs:alpha`.

---

## 4. Manual Release Workflow (GitHub + Docker Hub)

Releases are published manually from the local environment (no CI/CD workflows auto-pushing `:latest`).

### Rolling Tag Rules (`make push-dockerhub`)

| `VERSION` pattern | Exact tag pushed | Rolling tag pushed | Touches `:latest`? |
| --- | --- | --- | --- |
| `X.Y.Z-alpha.N` | `:X.Y.Z-alpha.N` | `:alpha` | No |
| `X.Y.Z-beta.N` | `:X.Y.Z-beta.N` | `:beta` | No |
| `X.Y.Z` (stable) | `:X.Y.Z` | `:latest` | Yes |

### One-Time Docker Hub Login

Generate a **Read & Write** Personal Access Token on Docker Hub, then sign in with Buildah:

```bash
buildah login -u rodrmigu docker.io
```

### First Release (`v0.1.0-alpha.1`)

```bash
git push -u origin main v0.1.0-alpha.1
make push-dockerhub
```

### Subsequent Releases

```bash
make bump V=0.1.0-alpha.2
make test-server                         # Optional: validate on server via SSH
git commit -am "Release v0.1.0-alpha.2"
make tag
git push origin main v0.1.0-alpha.2
make push-dockerhub
```

### Sync Docker Hub Overview (`README.md`)

`make push-dockerhub` automatically syncs `README.md` to the Docker Hub Overview page (`https://hub.docker.com/r/rodrmigu/keewebxs`). To update the Docker Hub Overview on its own (without rebuilding or pushing container images):

```bash
# Preview the transformed Markdown (rewrites screenshot & doc links to GitHub URLs)
./scripts/push-dockerhub-readme.sh --dry-run

# Push README.md to Docker Hub using your saved `buildah login` credentials
make push-dockerhub-readme
```

*(You can also pass `DOCKERHUB_TOKEN=<your-read-write-pat> make push-dockerhub-readme` without running `buildah login`.)*

### Verify Pull on Server

```bash
ssh server "docker pull rodrmigu/keewebxs:alpha && docker run --rm rodrmigu/keewebxs:alpha --version"
```

---

## 5. Environment Variables & Persistence

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `3000` | Port the server listens on inside the container |
| `HOST` | `0.0.0.0` | Network interface to bind to inside the container |
| `DATA_DIR` | `/app/data` | Directory where `.kdbx` vaults and `.keewebxs-server.json` are stored |
| `GOMEMLIMIT` | `32MiB` | Soft Go GC memory limit |
| `DEBUG` | `false` | Set `1` or `true` for verbose startup & HTTP request logs |
| `HTTPS` | `true` | Set `false` to force plain HTTP for troubleshooting even if TLS is configured |

- **Response Header:** Every HTTP response includes `X-KeeWebXS-Version`.
- **Health check:** Built-in `/app/keewebxs -healthcheck` probes `GET /api/health` every 30 seconds (supports both HTTP and TLS 1.3).
- **Backups:** Back up `./data` on the host to preserve all encrypted `.kdbx` vaults.
