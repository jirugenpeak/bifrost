#!/bin/sh
set -eu

mode=${1:-preview}
case "$mode" in
    preview) ;;
    release)
        : "${BIFROST_MAC_SIGN_IDENTITY:?Set the Developer ID Application identity}"
        : "${BIFROST_NOTARY_PROFILE:?Set the notarytool keychain profile}"
        ;;
    *) printf 'Usage: %s [preview|release]\n' "$0" >&2; exit 2 ;;
esac

repo=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$repo"
mkdir -p dist
stage=$(mktemp -d "$repo/dist/.mac-package.XXXXXX")
trap 'rm -rf "$stage"' EXIT
bundle="$stage/Bifrost"
app="$bundle/Bifrost.app"
mkdir -p "$bundle/bin" "$bundle/scripts" "$app/Contents/MacOS"
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags '-X main.defaultCommand=app' -o "$app/Contents/MacOS/bifrost" ./cmd/bifrost
ln -s ../Bifrost.app/Contents/MacOS/bifrost "$bundle/bin/bifrost"
cp scripts/macos-app.plist "$app/Contents/Info.plist"
cp README.md LICENSE "$bundle/"
cp -R docs "$bundle/"
cp scripts/install-mac-login.sh "$bundle/scripts/"

if [ "$mode" = release ]; then
    codesign --force --timestamp --options runtime --sign "$BIFROST_MAC_SIGN_IDENTITY" "$app"
    codesign --verify --strict "$app"
fi

archive="$stage/Bifrost-macos-arm64-$mode.zip"
ditto -c -k --norsrc --keepParent "$bundle" "$archive"
if [ "$mode" = release ]; then
    xcrun notarytool submit "$archive" --keychain-profile "$BIFROST_NOTARY_PROFILE" --wait --output-format json > "$stage/notarization.json"
    test "$(plutil -extract status raw -o - "$stage/notarization.json")" = Accepted
    xcrun stapler staple "$app"
    ditto -c -k --norsrc --keepParent "$bundle" "$archive"
fi
mv -f "$archive" "$repo/dist/"
printf '%s\n' "$repo/dist/${archive##*/}"
