#!/bin/bash
# Builds the release version of the Mac app and packs it for distribution.
#
#   app/Scripts/package.sh [OUTPUT_DIR]     (default: dist)
#
# Writes studyPal.app, the archive the updater downloads, and a disk image for
# new users. The app is signed ad hoc: it runs on any Mac with Apple silicon, but
# the first start has to be allowed in System Settings.
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
mkdir -p "${1:-$root/dist}"
output="$(cd "${1:-$root/dist}" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

xcodebuild -project "$root/app/studyPal.xcodeproj" -scheme studyPal \
  -configuration Release -destination 'generic/platform=macOS' \
  -derivedDataPath "$work/build" -quiet build

app="$work/studyPal.app"
ditto "$work/build/Build/Products/Release/studyPal.app" "$app"
codesign --verify --strict "$app"
# Wrong build settings cause these without an error.
if otool -l "$app/Contents/MacOS/studyPal" | grep -q __llvm_prf; then
  echo "the app is instrumented for code coverage" >&2; exit 1
fi
[ -f "$app/Contents/Resources/AppIcon.icns" ] || { echo "the app has no icon" >&2; exit 1; }
/usr/libexec/PlistBuddy -c 'Print :NSCalendarsFullAccessUsageDescription' "$app/Contents/Info.plist" >/dev/null
version="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$app/Contents/Info.plist")"

rm -rf "$output/studyPal.app"
ditto "$app" "$output/studyPal.app"

# Only plain files and folders: the updater refuses anything else, such as the
# ._ files tar adds for extended attributes.
COPYFILE_DISABLE=1 tar --no-xattrs --no-mac-metadata -czf "$output/studyPal_aarch64.app.tar.gz" -C "$work" studyPal.app

mkdir "$work/image"
ditto "$app" "$work/image/studyPal.app"
ln -s /Applications "$work/image/Applications"
hdiutil create -quiet -ov -volname studyPal -srcfolder "$work/image" -format UDZO \
  "$output/studyPal_${version}_aarch64.dmg"

echo "$version"
