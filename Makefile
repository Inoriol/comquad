.PHONY: build
build:
	go build -ldflags "-X main.version=$(shell git describe --tags --always 2>/dev/null || echo dev)" -o comquad ./cmd/comquad/

# ── Unit tests ────────────────────────────────────────────────────────────────

.PHONY: test-unit
test-unit:
	go test -count=1 -timeout 2m ./...

.PHONY: test-race
test-race:
	go test -race -count=1 -timeout 3m ./...

.PHONY: test-cover
test-cover:
	go test -cover -coverprofile=coverage.out -count=1 -timeout 2m ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

.PHONY: test-short
test-short:
	go test -short -count=1 -timeout 1m ./...

# ── Integration tests ─────────────────────────────────────────────────────────

TEST_GOARCH ?= $(shell uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')

# Linux binary for the test container (BLD-7: a plain `go build` on the host
# produces a binary for the host OS/libc, which fails inside the container).
.PHONY: build-linux
build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=$(TEST_GOARCH) \
		go build -ldflags "-X main.version=$(shell git describe --tags --always 2>/dev/null || echo dev)" \
		-o comquad ./cmd/comquad/

.PHONY: test-image
test-image:
	$(PODMAN) build -t comquad-test:latest -f tests/integration/Containerfile .

# The integration containers must run via a rootful podman (sudo): rootless
# podman inside a rootless container cannot create user namespaces with
# multiple uid mappings — newuidmap fails with EPERM, which breaks the
# rootless variant entirely (newuidmap needs CAP_SETUID in the parent
# namespace). Running the outer container rootful matches the verified
# Phase 9 cockpit-test setup. On CI (uid 0) PODMAN is plain podman.
PODMAN ?= $(shell if [ "$$(id -u)" = "0" ]; then echo podman; else echo "sudo -n podman"; fi)

# BLD-4: the container must boot systemd as PID 1, so it is started
# detached and the test run is executed via podman exec.
# CQ_REQUIRE_SYSTEMD=1 turns systemd-unavailable skips into hard failures.
.PHONY: systemd-ready
systemd-ready:
	@echo "Waiting for systemd in container $(CONTAINER)..."
	@$(PODMAN) exec $(CONTAINER) /bin/bash -ec ' \
		for i in $$(seq 1 120); do \
			state=$$(systemctl is-system-running 2>/dev/null || true); \
			case "$$state" in running|degraded) exit 0;; esac; \
			sleep 1; \
		done; \
		echo "systemd did not become ready within 120s"; exit 1'

define run_integration
	$(PODMAN) rm -f $(1) >/dev/null 2>&1 || true
	$(PODMAN) run -d --name $(1) --privileged \
		--cgroupns=host \
		-v /sys/fs/cgroup:/sys/fs/cgroup:rw \
		-v $(CURDIR):/workspace:z \
		-w /workspace \
		-e CQ_BINARY=/workspace/comquad \
		-e CQ_REQUIRE_SYSTEMD=1 \
		comquad-test:latest /sbin/init >/dev/null
	$(MAKE) --no-print-directory systemd-ready CONTAINER=$(1)
	# Best-effort pre-pull of the fixture images so each test's .image unit
	# hits the local podman store instead of the registry. The rootless
	# variant runs the tests as testuser, whose store is separate.
	$(PODMAN) exec $(1) /bin/bash -ec ' \
		images="docker.io/library/alpine:latest docker.io/library/nginx:alpine docker.io/library/busybox:latest docker.io/library/postgres:16-alpine"; \
		for img in $$images; do podman pull "$$img" >/dev/null 2>&1 || true; done; \
		chown testuser /run/user/1000 2>/dev/null || true; \
		for img in $$images; do \
			su - testuser -c "podman pull $$img" >/dev/null 2>&1 || true; \
		done'
	$(PODMAN) exec $(1) /bin/bash -ec $(2); \
	status=$$?; \
	$(PODMAN) rm -f $(1) >/dev/null; \
	exit $$status
endef

.PHONY: integration-root
integration-root: build-linux test-image
	$(call run_integration,comquad-integration-root, \
		'go test -tags integration -count=1 -timeout 30m ./tests/integration/...')

# testuser is uid 1000 in the image (first non-system user).
.PHONY: integration-rootless
integration-rootless: build-linux test-image
	$(call run_integration,comquad-integration-rootless, \
		'mkdir -p /run/user/1000 && chown testuser /run/user/1000 && \
		 su - testuser -c " \
			 export PATH=/usr/local/go/bin:$$PATH; \
			 export CQ_BINARY=/workspace/comquad; \
			 export CQ_REQUIRE_SYSTEMD=1; \
			 export XDG_RUNTIME_DIR=/run/user/1000; \
			 cd /workspace; \
			 go test -tags integration -count=1 -timeout 30m ./tests/integration/... \
		 "')

.PHONY: integration
integration: integration-root integration-rootless

# ── Cockpit plugin tests ──────────────────────────────────────────────────────

.PHONY: test-image-cockpit
test-image-cockpit: test-image
	podman build -t cockpit-comquad-test:latest -f cockpit-comquad/test/browser/Containerfile .

.PHONY: integration-cockpit
integration-cockpit: build test-image-cockpit
	cd cockpit-comquad && npm ci && npm run build
	# CKP-35: the container must boot systemd (PID 1), so it runs detached
	# and the tests are executed via podman exec.
	- podman rm -f cockpit-comquad-test 2>/dev/null || true
	podman run -d --name cockpit-comquad-test --privileged \
		--cgroupns=host \
		-v /sys/fs/cgroup:/sys/fs/cgroup:rw \
		-v $(shell pwd):/workspace:z \
		cockpit-comquad-test:latest /sbin/init
	@echo "Waiting for systemd..."
	podman exec cockpit-comquad-test /bin/bash -c " \
		for i in $$(seq 1 90); do \
			state=$$(systemctl is-system-running 2>/dev/null || true); \
			case \"$$state\" in running|degraded) break;; esac; \
			sleep 1; \
		done; \
		systemctl is-system-running >/dev/null 2>&1 || systemctl is-system-running 2>/dev/null | grep -q degraded"
	podman exec cockpit-comquad-test /bin/bash -c " \
		set -e; \
		/vm.install; \
		python3 /test-comquad.py"
	@status=$$?; podman rm -f cockpit-comquad-test >/dev/null; exit $$status
