BINARY := ddcbright
SPIKE := hidspike
KEYS := keyspy
IDENTIFIER := com.sitole.ddcbright
GO ?= go

.PHONY: build sign dev-sign spike spike-ent keyspy clean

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

# Event tap needs the accessibility grant, which drops when the signature
# changes, so sign with IDENTITY when one exists: make keyspy IDENTITY="ddc-dev"
keyspy:
	@command -v $(GO) >/dev/null || { echo 'go not found: brew install go'; exit 1; }
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags "-s -w" -o $(KEYS) ./cmd/keyspy
	codesign --force --sign "$(or $(IDENTITY),-)" --identifier $(IDENTIFIER).keyspy $(KEYS)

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
	rm -f $(BINARY) $(SPIKE) $(KEYS)
