#!/usr/bin/env bash
# Signs the packaged app with the Developer ID certificate, has Apple notarize
# it and puts it into a disk image, which is signed and notarized as well. The
# release workflow calls this after `wails3 package`.
set -euo pipefail
cd "$(dirname "$0")/../.."

for name in APPLE_CERTIFICATE APPLE_CERTIFICATE_PASSWORD APPLE_NOTARY_KEY APPLE_NOTARY_KEY_ID APPLE_NOTARY_ISSUER_ID; do
  [[ -n ${!name:-} ]] || { echo "::error::The secret $name is missing"; exit 1; }
done

app=bin/cloudCommander.app
dmg=bin/cloudCommander.dmg
secrets=$(mktemp -d)
keychain=$secrets/release.keychain-db
keychain_password=$(uuidgen)

cleanup() {
  security delete-keychain "$keychain" 2>/dev/null || true
  rm -rf "$secrets"
}
trap cleanup EXIT

import_certificate() {
  local others
  base64 --decode <<<"$APPLE_CERTIFICATE" >"$secrets/certificate.p12"
  security create-keychain -p "$keychain_password" "$keychain"
  security set-keychain-settings "$keychain" # no lock while Apple checks the app
  security unlock-keychain -p "$keychain_password" "$keychain"
  security import "$secrets/certificate.p12" -k "$keychain" -f pkcs12 \
    -P "$APPLE_CERTIFICATE_PASSWORD" -T /usr/bin/codesign >/dev/null
  # Without this, codesign waits for someone to allow the use of the key.
  security set-key-partition-list -S apple-tool:,apple: -s -k "$keychain_password" "$keychain" >/dev/null
  # codesign only finds certificates in keychains of the search list.
  others=$(security list-keychains -d user | xargs -n 1)
  # shellcheck disable=SC2086 # one argument per keychain
  security list-keychains -d user -s "$keychain" $others
}

notarize() {
  wails3 tool sign --input "$1" --identity "$identity" --notarize \
    --notary-key "$secrets/notary.p8" --notary-key-id "$APPLE_NOTARY_KEY_ID" --notary-issuer-id "$APPLE_NOTARY_ISSUER_ID"
  xcrun stapler validate "$1"
}

import_certificate
identity=$(security find-identity -v -p codesigning "$keychain" |
  awk '/"Developer ID Application: / { hash = $2 } END { print hash }')
[[ -n $identity ]] || { echo "::error::APPLE_CERTIFICATE has no valid Developer ID Application certificate"; exit 1; }
printf '%s\n' "$APPLE_NOTARY_KEY" >"$secrets/notary.p8"

notarize "$app"
spctl --assess --type execute --verbose "$app"
wails3 task darwin:create:dmg
notarize "$dmg"
