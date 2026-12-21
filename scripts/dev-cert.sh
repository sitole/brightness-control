#!/bin/sh
# One-time self-signed code-signing identity, so a permission grant survives
# rebuilds. Ad-hoc signatures change on every build and drop the grant.
set -e

name=ddc-dev
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

openssl req -x509 -newkey rsa:2048 -sha256 -days 3650 -nodes \
	-keyout "$dir/key.pem" -out "$dir/cert.pem" -subj "/CN=$name" \
	-addext "extendedKeyUsage=codeSigning" \
	-addext "basicConstraints=critical,CA:false" 2>/dev/null

openssl pkcs12 -export -inkey "$dir/key.pem" -in "$dir/cert.pem" \
	-name "$name" -out "$dir/id.p12" -passout pass:

security import "$dir/id.p12" -k "$HOME/Library/Keychains/login.keychain-db" -P '' -T /usr/bin/codesign

# Best effort: user-domain trust. Signing works without it, verification of the
# resulting binary does not.
security add-trusted-cert -r trustRoot -k "$HOME/Library/Keychains/login.keychain-db" \
	"$dir/cert.pem" >/dev/null 2>&1 || echo "trust not set, signing still works"

security find-identity -v -p codesigning | grep "\"$name\""
