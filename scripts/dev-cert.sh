#!/bin/sh
# One-time self-signed code-signing identity, so a permission grant survives
# rebuilds. Ad-hoc signatures change on every build and drop the grant.
set -e

name=ddc-dev
pass=ddc-dev
keychain="$HOME/Library/Keychains/login.keychain-db"

if security find-identity -v -p codesigning 2>/dev/null | grep "\"$name\"" | grep -qv Invalid; then
	echo "identity $name is already valid"
	exit 0
fi

# A stale identity without the required extensions shadows the new one.
security delete-identity -c "$name" -k "$keychain" >/dev/null 2>&1 || true

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

# macOS's code-signing policy wants a critical keyUsage holding digitalSignature
# and nothing else, a critical EKU holding only codeSigning, and CA:false.
openssl req -x509 -newkey rsa:2048 -sha256 -days 3650 -nodes \
	-keyout "$dir/key.pem" -out "$dir/cert.pem" -subj "/CN=$name" \
	-addext "basicConstraints=critical,CA:false" \
	-addext "keyUsage=critical,digitalSignature" \
	-addext "extendedKeyUsage=critical,codeSigning" 2>/dev/null

# The Security importer rejects the modern PKCS12 MAC, so start from the oldest
# encoding and fall back to whatever the local openssl defaults to.
export_p12() {
	openssl pkcs12 -export -inkey "$dir/key.pem" -in "$dir/cert.pem" \
		-name "$name" -out "$dir/id.p12" -passout "pass:$pass" "$@" 2>/dev/null
}

export_p12 -legacy -macalg sha1 -keypbe PBE-SHA1-3DES -certpbe PBE-SHA1-3DES ||
	export_p12 ||
	{ echo 'no PKCS12 encoding worked'; exit 1; }

security import "$dir/id.p12" -k "$keychain" -P "$pass" -T /usr/bin/codesign -A
security set-key-partition-list -S "apple-tool:,apple:,codesign:" -s -k "" "$keychain" >/dev/null 2>&1 || true
security add-trusted-cert -p codeSign -k "$keychain" "$dir/cert.pem"

# Prove it before the grant gets bound to a signature that cannot be used.
cp /bin/echo "$dir/probe"
codesign --force --sign "$name" "$dir/probe"
security find-identity -v -p codesigning | grep "\"$name\""
