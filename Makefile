IMAGE_NAME        ?= keewebxs
VERSION           := $(shell tr -d '[:space:]' < VERSION)
BUILDAH_ISOLATION ?= chroot
PLATFORMS         ?= linux/amd64,linux/arm64
SERVER_SSH        ?= server
DOCKERHUB_USER    ?= rodrmigu
DOCKERHUB_REPO    ?= docker.io/$(DOCKERHUB_USER)/$(IMAGE_NAME)

.PHONY: help version check-version bump test build build-image build-multiarch test-server push-dockerhub push-dockerhub-readme tag

help:
	@echo "KeeWebXS ($(VERSION)) — Available targets:"
	@echo "  make version                 Print current version from VERSION"
	@echo "  make check-version           Verify all versioned files match VERSION"
	@echo "  make bump V=0.1.0-alpha.2    Validate and sync VERSION across all files"
	@echo "  make test                    Run Go test suite"
	@echo "  make build                   Build frontend + static Go binary and verify --version"
	@echo "  make build-image             Build local single-arch image (localhost/$(IMAGE_NAME):$(VERSION) & :test)"
	@echo "  make build-multiarch         Build multi-arch Buildah manifest ($(PLATFORMS))"
	@echo "  make test-server             Stream localhost/$(IMAGE_NAME):test to $(SERVER_SSH) via SSH"
	@echo "  make push-dockerhub          Build & push multi-arch manifest + rolling tag + README to $(DOCKERHUB_REPO)"
	@echo "  make push-dockerhub-readme   Sync README.md (with GitHub image URLs) to Docker Hub Overview"
	@echo "  make tag                     Verify clean git tree + version sync and create annotated tag v$(VERSION)"

version:
	@echo "$(VERSION)"

check-version:
	@./scripts/set-version.sh --check

bump:
	@if [ -z "$(V)" ]; then \
		echo "Usage: make bump V=0.1.0-alpha.2" >&2; \
		exit 1; \
	fi
	@./scripts/set-version.sh "$(V)"

test:
	go test -v ./...

build: check-version
	@echo "Building KeeWebXS v$(VERSION)..."
	APP_VERSION="$(VERSION)" npm run build
	mkdir -p bin
	CGO_ENABLED=0 go build -tags embed_dist -trimpath \
		-ldflags="-s -w -X main.Version=$(VERSION)" \
		-o bin/$(IMAGE_NAME) ./cmd/$(IMAGE_NAME)
	@GOT=$$(./bin/$(IMAGE_NAME) --version); \
	echo "Built binary version: $$GOT"; \
	if [ "$$GOT" != "$(VERSION)" ]; then \
		echo "Error: binary --version ($$GOT) != VERSION ($(VERSION))" >&2; \
		exit 1; \
	fi

build-image: check-version
	buildah bud \
		--isolation="$(BUILDAH_ISOLATION)" \
		--build-arg APP_VERSION="$(VERSION)" \
		-t "localhost/$(IMAGE_NAME):$(VERSION)" \
		-t "localhost/$(IMAGE_NAME):test" \
		.

build-multiarch: check-version
	-buildah manifest rm "localhost/$(IMAGE_NAME):$(VERSION)" 2>/dev/null || true
	buildah manifest create "localhost/$(IMAGE_NAME):$(VERSION)"
	buildah bud \
		--isolation="$(BUILDAH_ISOLATION)" \
		--platform "$(PLATFORMS)" \
		--manifest "localhost/$(IMAGE_NAME):$(VERSION)" \
		--build-arg APP_VERSION="$(VERSION)" \
		.

test-server: build-image
	@echo "Streaming localhost/$(IMAGE_NAME):test to $(SERVER_SSH)..."
	buildah push -q "localhost/$(IMAGE_NAME):test" "docker-archive:/dev/stdout:$(IMAGE_NAME):test" \
		| ssh "$(SERVER_SSH)" "docker load"

push-dockerhub: build-multiarch
	@if ! buildah login --get-login docker.io >/dev/null 2>&1; then \
		echo "Error: not logged in to docker.io. Run: buildah login -u $(DOCKERHUB_USER) docker.io" >&2; \
		exit 1; \
	fi
	@echo "Pushing $(DOCKERHUB_REPO):$(VERSION)..."
	buildah manifest push --all \
		"localhost/$(IMAGE_NAME):$(VERSION)" \
		"docker://$(DOCKERHUB_REPO):$(VERSION)"
	@case "$(VERSION)" in \
		*-alpha*) ROLLING_TAG="alpha" ;; \
		*-beta*)  ROLLING_TAG="beta" ;; \
		*-*)      ROLLING_TAG="" ;; \
		*)        ROLLING_TAG="latest" ;; \
	esac; \
	if [ -n "$$ROLLING_TAG" ]; then \
		echo "Pushing rolling tag $(DOCKERHUB_REPO):$$ROLLING_TAG..."; \
		buildah manifest push --all \
			"localhost/$(IMAGE_NAME):$(VERSION)" \
			"docker://$(DOCKERHUB_REPO):$$ROLLING_TAG"; \
	fi
	@$(MAKE) push-dockerhub-readme

push-dockerhub-readme:
	DOCKERHUB_USER="$(DOCKERHUB_USER)" IMAGE_NAME="$(IMAGE_NAME)" ./scripts/push-dockerhub-readme.sh

tag: check-version
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "Error: git working tree is not clean. Commit or stash changes before tagging." >&2; \
		git status --short >&2; \
		exit 1; \
	fi
	@if git rev-parse "v$(VERSION)" >/dev/null 2>&1; then \
		echo "Error: tag v$(VERSION) already exists." >&2; \
		exit 1; \
	fi
	git tag -a "v$(VERSION)" -m "Release v$(VERSION)"
	@echo "Created annotated tag v$(VERSION)."
	@echo "Push with: git push origin main v$(VERSION)"
