#!/bin/sh
# One-time self-signed code-signing identity, so a permission grant survives
# rebuilds. Ad-hoc signatures change on every build and drop the grant.
set -e

name=ddc-dev
pass=ddc-dev
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

openssl req -x509 -newkey rsa:2048 -sha256 -days 3650 -nodes \
	-keyout "$dir/key.pem" -out "$dir/cert.pem" -subj "/CN=$name" \
	-addext "extendedKeyUsage=codeSigning" \
	-addext "basicConstraints=critical,CA:false" 2>/dev/null

# The legacy Security importer rejects the modern PKCS12 MAC, so try the oldest
# encoding the local openssl can write before falling back.
export_p12() {
	openssl pkcs12 -export -inkey "$dir/key.pem" -in "$dir/cert.pem" \
		-name "$name" -out "$dir/id.p12" -passout "pass:$pass" "$@" 2>/dev/null
}

export_p12 -legacy || export_p12 -macalg sha1 || export_p12 || {
	echo 'could not build a PKCS12 the keychain accepts'
	exit 1
}

# -A lets codesign reach the key without a dialog on every build.
security import "$dir/id.p12" -k "$HOME/Library/Keychains/login.keychain-db" -P "$pass" -T /usr/bin/codesign -A

# Best effort: user-domain trust. Signing works without it, verifying does not.
security add-trusted-cert -r trustRoot -k "$HOME/Library/Keychains/login.keychain-db" \
	"$dir/cert.pem" >/dev/null 2>&1 || echo "trust not set, signing still works"

security find-identity -v -p codesigning | grep "\"$name\""
