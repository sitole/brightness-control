BINARY := ddcbright
IDENTIFIER := com.sitole.ddcbright
GO ?= go

.PHONY: build sign dev-sign clean

build:
	@command -v $(GO) >/dev/null || { echo 'go not found: brew install go'; exit 1; }
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags "-s -w" -o $(BINARY) .
	@echo "built ./$(BINARY) (ad-hoc signed by sign target)"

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
	rm -f $(BINARY)
