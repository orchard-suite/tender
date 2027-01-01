PREFIX  ?= $(HOME)/.local
VERSION := $(shell cat VERSION)
LDFLAGS := -s -w -X github.com/orchard-suite/tender/internal/cli.Version=$(VERSION)

.PHONY: install build lib test check land scan

# The default: build tender and install it. When this user's service is
# installed, it is installed again, so it runs the new build.
install: build
	mkdir -p "$(PREFIX)/bin"
	install -m 0755 dist/tender "$(PREFIX)/bin/tender"
	@if [ -f "$(HOME)/Library/LaunchAgents/io.github.orchard-suite.tender.plist" ] || \
	    [ -f "$(HOME)/.config/systemd/user/tender.service" ]; then \
		"$(PREFIX)/bin/tender" install; \
	fi

# The Developer ID on this Mac, when it has one.
SIGN_ID := $(shell [ "$$(uname)" = Darwin ] && security find-identity -v -p codesigning 2>/dev/null | awk '/Developer ID Application/ {print $$2; exit}')

# On a Mac with a Developer ID, the build is signed the way a release is, so
# the keychain keeps trusting it with the device key, and it carries the
# sign-in library signed with the same ID, so the hardened runtime loads it.
build: lib
	go build -trimpath -ldflags "$(LDFLAGS)" -o dist/tender ./cmd/tender
	@if [ -n "$(SIGN_ID)" ]; then codesign --force --timestamp --options runtime --identifier io.github.orchard-suite.tender --sign "$(SIGN_ID)" dist/tender; fi

# The sign-in library for this machine's platform, where Tender has one.
lib:
	@case "$$(go env GOOS)" in darwin|windows) SIGN_ID="$(SIGN_ID)" scripts/msalruntime.sh "$$(go env GOOS)/$$(go env GOARCH)" ;; esac

test:
	go test ./...

# Every operating system's code is vetted from any one of them.
check: scan
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run gofmt -w ." >&2; exit 1; }
	go vet ./...
	GOOS=linux go vet ./...
	GOOS=windows go vet ./...
	go test ./...

# Lands main: release-damnit land runs the config's check (make check) on
# exactly what lands and signs its proof, which the release verifies. From a
# worktree: make land BRANCH=<branch>.
land:
	release-damnit land $(BRANCH)

# Security flaws: the scanner reads what this change adds, and laws/caliper.yaml
# says what stops it. A machine without code-scan says so and goes on.
scan:
	@if command -v code-scan >/dev/null; then code-scan; else echo "scan: code-scan is not installed here, so the code was not scanned" >&2; fi
