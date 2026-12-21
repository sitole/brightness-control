BINARY := ddcbright
SPIKE := hidspike
KEYS := keyspy
DAEMON := brightd
IDENTIFIER := com.sitole.ddcbright
GO ?= go

# Use the stable self-signed identity when it exists; ad-hoc loses the grant.
SIGN_ID := $(shell security find-identity -v -p codesigning 2>/dev/null | grep -q '"ddc-dev"' && echo ddc-dev || echo -)

.PHONY: build cert sign dev-sign spike spike-ent keyspy daemon install uninstall restart clean

build:
	@command -v $(GO) >/dev/null || { echo 'go not found: brew install go'; exit 1; }
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags "-s -w" -o $(BINARY) .
	@echo "built ./$(BINARY) (ad-hoc signed by sign target)"

# The HID spike has no permission needs; it only has to be signed at all
# because an unsigned binary changes signature on every build.
spike:
	@command -v $(GO) >/dev/null || { echo 'go not found: brew install go'; exit 1; }
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags "-s -w" -o $(SPIKE) ./cmd/hidspike
	codesign --force --sign - --identifier $(IDENTIFIER).spike $(SPIKE)

# Same binary with the virtual-device entitlement. Ad-hoc signatures may not be
# allowed to carry it, in which case the process is killed at launch.
spike-ent:
	@command -v $(GO) >/dev/null || { echo 'go not found: brew install go'; exit 1; }
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags "-s -w" -o $(SPIKE) ./cmd/hidspike
	codesign --force --sign - --entitlements cmd/hidspike/hidspike.entitlements --identifier $(IDENTIFIER).spike $(SPIKE)
	codesign -d --entitlements - $(SPIKE)

# One-time: stable signing identity so permission grants survive rebuilds.
cert:
	sh scripts/dev-cert.sh

# Event tap needs the accessibility grant, which drops when the signature
# changes, so run make cert once and keep the identity stable.
keyspy:
	@command -v $(GO) >/dev/null || { echo 'go not found: brew install go'; exit 1; }
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags "-s -w" -o $(KEYS) ./cmd/keyspy
	codesign --force --sign "$(or $(IDENTITY),$(SIGN_ID))" --identifier $(IDENTIFIER).keyspy $(KEYS)
	@echo "signed with $(or $(IDENTITY),$(SIGN_ID))"

daemon:
	@command -v $(GO) >/dev/null || { echo 'go not found: brew install go'; exit 1; }
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags "-s -w" -o $(DAEMON) ./cmd/brightd
	codesign --force --sign "$(or $(IDENTITY),$(SIGN_ID))" --identifier $(IDENTIFIER).daemon $(DAEMON)
	@echo "signed with $(or $(IDENTITY),$(SIGN_ID))"

# Login agent. Run make daemon first; the agent runs the installed copy.
install: daemon
	sh scripts/install-agent.sh

uninstall:
	sh scripts/uninstall-agent.sh

# The install already reloads the agent; a kick covers a job that was left alone.
restart: install
	launchctl kickstart -k "gui/$$UID/com.sitole.ddcbright" 2>/dev/null || true

# Ad-hoc signature. Needed at all because an unsigned binary gets a different
# signature on every build, which drops any permission grant.
sign: build
	codesign --force --sign - --identifier $(IDENTIFIER) $(BINARY)
	codesign --verify --verbose=1 $(BINARY)

# Sign with a self-signed identity so the grant survives rebuilds:
# make dev-sign IDENTITY="ddc-dev"
dev-sign: build
	@test -n "$(IDENTITY)" || { echo 'IDENTITY is required, for example IDENTITY="ddc-dev"'; exit 1; }
	codesign --force --sign "$(IDENTITY)" --identifier $(IDENTIFIER) $(BINARY)
	codesign --verify --verbose=1 $(BINARY)

clean:
	rm -f $(BINARY) $(SPIKE) $(KEYS) $(DAEMON)
