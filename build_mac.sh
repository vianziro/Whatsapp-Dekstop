#!/usr/bin/env bash
set -e

APP_NAME="WhatsApp Desk"
# Version SSOT: appVersion in updater.go. A bare call used to default to a
# stale hardcoded number — 1.6.6 was briefly built with a 1.6.4 Info.plist and
# (on Windows) a 1.6.4 appVersion stamp, which makes the in-app updater see
# the app as outdated forever. Derive the default; $1 still overrides.
VERSION="${1:-$(sed -n 's/^var appVersion = "\(.*\)"$/\1/p' updater.go)}"
if [ -z "$VERSION" ]; then
    echo "ERROR: cannot read appVersion from updater.go; pass the version as \$1" >&2
    exit 1
fi
echo "Building WhatsApp Desk v${VERSION}"
BINARY_NAME="WhatsApp"
BUNDLE_DIR="${APP_NAME}.app"
CONTENTS_DIR="${BUNDLE_DIR}/Contents"
MACOS_DIR="${CONTENTS_DIR}/MacOS"
RESOURCES_DIR="${CONTENTS_DIR}/Resources"

echo "Building universal binary for macOS (arm64 + x86_64)..."
rm -f "${BINARY_NAME}_mac" "${BINARY_NAME}_arm64" "${BINARY_NAME}_amd64"

# The linker derives LC_BUILD_VERSION's minos from this (SDK 14.2 defaults to
# 13.0, which made the shipped binary refuse to load on Monterey and silently
# falsified the README's macOS requirement — #66, #67). 12.0 is the floor the
# Go 1.26 runtime itself supports.
export MACOSX_DEPLOYMENT_TARGET="12.0"

# cgo does not invalidate its object cache when a vendored C/C++ *header*
# changes: Go hashes the package's .go/.c/.cc sources, not every transitively
# included .h. Editing libs/webview/include/webview.h therefore kept reusing a
# stale object file, and the shipped app silently ran without the per-account
# WKWebsiteDataStore code -- two accounts shared one WhatsApp session. Hash the
# native sources and purge the cache whenever they change so a header edit can
# never be ignored again.
NATIVE_SOURCES=(
    "vendor/github.com/webview/webview_go/webview.cc"
    "vendor/github.com/webview/webview_go/glue.c"
    "vendor/github.com/webview/webview_go/libs/webview/include/webview.h"
)
NATIVE_HASH="$(cat "${NATIVE_SOURCES[@]}" | shasum -a 256 | awk '{print $1}')"
STAMP_FILE=".build-native.hash"
if [ ! -f "${STAMP_FILE}" ] || [ "$(cat "${STAMP_FILE}")" != "${NATIVE_HASH}" ]; then
    echo "Native webview sources changed - clearing stale Go build cache..."
    go clean -cache
    printf '%s' "${NATIVE_HASH}" > "${STAMP_FILE}"
fi

LDFLAGS="-s -w -buildid= -X main.appVersion=${VERSION}"
LIPO="/usr/bin/lipo"
if [ -x "$LIPO" ] && \
   CGO_ENABLED=1 GOARCH=arm64 CGO_CFLAGS="-arch arm64" CGO_LDFLAGS="-arch arm64" GOTOOLCHAIN=local go build -ldflags="${LDFLAGS}" -trimpath -o "${BINARY_NAME}_arm64" . && \
   CGO_ENABLED=1 GOARCH=amd64 CGO_CFLAGS="-arch x86_64" CGO_LDFLAGS="-arch x86_64" GOTOOLCHAIN=local go build -ldflags="${LDFLAGS}" -trimpath -o "${BINARY_NAME}_amd64" .; then
    "$LIPO" -create -output "${BINARY_NAME}_mac" "${BINARY_NAME}_arm64" "${BINARY_NAME}_amd64"
    rm -f "${BINARY_NAME}_arm64" "${BINARY_NAME}_amd64"
    echo "Successfully built universal binary (Apple Silicon + Intel)"
else
    echo "Falling back to native host architecture build..."
    GOTOOLCHAIN=local go build -ldflags="${LDFLAGS}" -trimpath -o "${BINARY_NAME}_mac" .
fi

# Refuse to package a binary that lacks the profile-selection code. This is the
# exact failure that shipped a broken multi-account build, so it is now a hard
# build-time gate rather than something only noticed at runtime.
if ! grep -aq "wa-desk-profile" "${BINARY_NAME}_mac"; then
    echo "ERROR: ${BINARY_NAME}_mac is missing the WKWebsiteDataStore profile code." >&2
    echo "       Account isolation would silently fail. Aborting." >&2
    rm -f "${BINARY_NAME}_mac"
    exit 1
fi
echo "Verified: per-account profile code is present in the binary."

echo "Packaging ${BUNDLE_DIR}..."
rm -rf "${BUNDLE_DIR}"
mkdir -p "${MACOS_DIR}" "${RESOURCES_DIR}"

if [ -f "AppIcon.icns" ]; then
    cp "AppIcon.icns" "${RESOURCES_DIR}/AppIcon.icns"
fi

# Keep SwiftUI outside the page and load it only when a menu item is selected.
mkdir -p "$CONTENTS_DIR/Frameworks"
panel_tmp="$(mktemp -d)"
trap 'rm -rf "$panel_tmp"' EXIT
for arch in arm64 x86_64; do
    xcrun swiftc -O -emit-library -module-name DeskPanel -target "$arch-apple-macos12.0" \
        -Xlinker -install_name -Xlinker @rpath/DeskPanel.dylib \
        macos/DeskPanel.swift -o "$panel_tmp/$arch.dylib"
done
lipo -create "$panel_tmp/arm64.dylib" "$panel_tmp/x86_64.dylib" -output "$CONTENTS_DIR/Frameworks/DeskPanel.dylib"
for arch in arm64 x86_64; do
    nm -arch "$arch" -gU "$CONTENTS_DIR/Frameworks/DeskPanel.dylib" | grep -q " T _deskShowPanel$" || { echo "Missing SwiftUI entry point for $arch"; exit 1; }
done
cp "${BINARY_NAME}_mac" "${MACOS_DIR}/${BINARY_NAME}"
chmod +x "${MACOS_DIR}/${BINARY_NAME}"

cat << EOF > "${CONTENTS_DIR}/Info.plist"
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleExecutable</key>
    <string>WhatsApp</string>
    <key>CFBundleIdentifier</key>
    <string>com.whatsapp.desk</string>
    <key>CFBundleName</key>
    <string>WhatsApp Desk</string>
    <key>CFBundleDisplayName</key>
    <string>WhatsApp Desk</string>
    <key>CFBundleIconFile</key>
    <string>AppIcon</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleShortVersionString</key>
    <string>${VERSION}</string>
    <key>LSMinimumSystemVersion</key>
    <string>12.0</string>
    <key>NSHighResolutionCapable</key>
    <true/>
    <key>NSRequiresAquaSystemAppearance</key>
    <false/>
    <key>NSCameraUsageDescription</key>
    <string>WhatsApp requires camera access for video calls.</string>
    <key>NSMicrophoneUsageDescription</key>
    <string>WhatsApp requires microphone access for voice and video calls.</string>
</dict>
</plist>
EOF

LOCAL_SIGN_NAME="${WA_MAC_LOCAL_SIGN_NAME:-WhatsApp Desk Local Signing}"
echo "Code signing ${BUNDLE_DIR} (hardened runtime)..."
xattr -cr "${BUNDLE_DIR}" 2>/dev/null || true
if command -v codesign >/dev/null 2>&1; then
    if [ -n "${WA_MAC_SIGN_IDENTITY:-}" ]; then
        if [ -f "WhatsAppDesk.entitlements" ]; then
            codesign --force --deep --timestamp --options runtime --entitlements WhatsAppDesk.entitlements \
                --sign "${WA_MAC_SIGN_IDENTITY}" "${BUNDLE_DIR}"
        else
            codesign --force --deep --timestamp --options runtime --sign "${WA_MAC_SIGN_IDENTITY}" "${BUNDLE_DIR}"
        fi
    elif [ "${WA_MAC_ADHOC:-0}" != "1" ] && security find-certificate -c "${LOCAL_SIGN_NAME}" >/dev/null 2>&1; then
        # Stable self-signed identity (see make_mac_signing_identity.sh). macOS
        # binds the keychain item WebKit keeps the WebCrypto master key in -
        # the key that encrypts the WhatsApp session in IndexedDB - to the
        # app's designated requirement. An ad-hoc signature changes that
        # requirement on EVERY build, so every rebuild or update asked for the
        # login password again ("WhatsApp Desk wants to use ... WebCrypto
        # Master Key"), and answering Deny left WhatsApp unable to read its own
        # session: "A database error occurred ... relink your device" (#74).
        # A certificate-based requirement stays identical across builds, so
        # "Always Allow" sticks.
        if [ -f "WhatsAppDesk.entitlements" ]; then
            codesign --force --deep --options runtime --entitlements WhatsAppDesk.entitlements \
                --sign "${LOCAL_SIGN_NAME}" "${BUNDLE_DIR}"
        else
            codesign --force --deep --options runtime --sign "${LOCAL_SIGN_NAME}" "${BUNDLE_DIR}"
        fi
        echo "Signed with the stable local identity '${LOCAL_SIGN_NAME}' (keychain access survives rebuilds; not notarized)."
    else
        if [ -f "WhatsAppDesk.entitlements" ]; then
            codesign --force --deep --options runtime --entitlements WhatsAppDesk.entitlements -s - "${BUNDLE_DIR}"
        else
            codesign --force --deep --options runtime -s - "${BUNDLE_DIR}"
        fi
        echo "Notice: ad-hoc signature only; Gatekeeper notarization requires WA_MAC_SIGN_IDENTITY."
        echo "Notice: every ad-hoc build asks for keychain access again (WebCrypto Master Key)."
        echo "        Run 'bash make_mac_signing_identity.sh' once to sign with a stable local identity instead."
    fi
    codesign --verify --deep --strict --verbose=2 "${BUNDLE_DIR}"
    echo "Bundle signature verified."
else
    echo "ERROR: codesign is required to package a macOS application." >&2
    exit 1
fi

if [ -n "${WA_MAC_NOTARY_PROFILE:-}" ]; then
    if [ -z "${WA_MAC_SIGN_IDENTITY:-}" ]; then
        echo "ERROR: notarization requires WA_MAC_SIGN_IDENTITY." >&2
        exit 1
    fi
    if ! command -v xcrun >/dev/null 2>&1; then
        echo "ERROR: xcrun is required for notarization." >&2
        exit 1
    fi
    NOTARY_ZIP="${BUNDLE_DIR}.notary.zip"
    rm -f "${NOTARY_ZIP}"
    ditto -c -k --keepParent "${BUNDLE_DIR}" "${NOTARY_ZIP}"
    xcrun notarytool submit "${NOTARY_ZIP}" --keychain-profile "${WA_MAC_NOTARY_PROFILE}" --wait
    xcrun stapler staple "${BUNDLE_DIR}"
    xcrun stapler validate "${BUNDLE_DIR}"
    rm -f "${NOTARY_ZIP}"
    echo "Notarization ticket stapled and verified."
elif [ -n "${WA_MAC_SIGN_IDENTITY:-}" ]; then
    echo "Notice: Developer ID signed, but not notarized (WA_MAC_NOTARY_PROFILE is not configured)."
fi

if command -v hdiutil >/dev/null 2>&1; then
    echo "Creating DMG installer (WhatsApp-Desk-macOS-Universal.dmg)..."
    DMG_DIR="dmg_temp"
    rm -rf "${DMG_DIR}" "WhatsApp-Desk-macOS-Universal.dmg" "WhatsApp-macOS-Universal.dmg"
    mkdir -p "${DMG_DIR}"
    cp -R "${BUNDLE_DIR}" "${DMG_DIR}/"
    ln -s /Applications "${DMG_DIR}/Applications"
    if [ -f "dmg_background.png" ]; then
        mkdir -p "${DMG_DIR}/.background"
        cp "dmg_background.png" "${DMG_DIR}/.background/background.png"
    fi
    if hdiutil create -volname "WhatsApp Desk" -srcfolder "${DMG_DIR}" -ov -format UDZO "WhatsApp-Desk-macOS-Universal.dmg" 2>/dev/null; then
        cp "WhatsApp-Desk-macOS-Universal.dmg" "WhatsApp-macOS-Universal.dmg"
        echo "Successfully created DMG installer."
    else
        echo "Notice: DMG creation skipped in sandbox environment. ZIP bundle will be created."
    fi
    rm -rf "${DMG_DIR}"
fi

echo "Creating ZIP bundle (WhatsApp-Desk-macOS-Universal.zip)..."
rm -f "WhatsApp-Desk-macOS-Universal.zip" "WhatsApp-macOS-Universal.zip"
zip -r -y -q "WhatsApp-Desk-macOS-Universal.zip" "${BUNDLE_DIR}"
cp "WhatsApp-Desk-macOS-Universal.zip" "WhatsApp-macOS-Universal.zip"

echo "Done! Built ${BUNDLE_DIR} and ZIP bundle."
