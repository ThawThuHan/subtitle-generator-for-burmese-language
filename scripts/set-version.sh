#!/usr/bin/env bash
# Stamps a release version into the app's build files (the Mac Info.plist, the Windows file
# details and installer), replacing the version that app/build/config.yml holds now, and into
# app/version.go, which says "dev" until then and which the app's update check reads.
#
#   scripts/set-version.sh v0.2.0      # or 0.2.0; a suffix such as -beta.1 is dropped
#
# The release workflow runs it on its own checkout; nothing needs committing.
set -euo pipefail

want=${1:?usage: set-version.sh vX.Y.Z}
if [[ ! $want =~ ^v?([0-9]+\.[0-9]+\.[0-9]+) ]]; then
	echo "set-version: '$want' does not start with a version such as v0.2.0" >&2
	exit 1
fi
new=${BASH_REMATCH[1]}

build="$(cd "$(dirname "$0")/../app/build" && pwd)"
old=$(sed -n 's/^ *version: "\([0-9.]*\)".*/\1/p' "$build/config.yml")
if [ -z "$old" ]; then
	echo "set-version: no version found in $build/config.yml" >&2
	exit 1
fi

gofile="$build/../version.go"
if ! grep -q '^const appVersion = "dev"' "$gofile"; then
	echo 'set-version: app/version.go does not say: const appVersion = "dev"' >&2
	exit 1
fi

files=(
	config.yml
	darwin/Info.plist
	darwin/Info.dev.plist
	windows/info.json
	windows/wails.exe.manifest
	windows/nsis/wails_tools.nsh
)
for f in "${files[@]}"; do
	if ! grep -qF "$old" "$build/$f"; then
		echo "set-version: $f does not contain $old" >&2
		exit 1
	fi
	OLD=$old NEW=$new perl -pi -e 's/(?<![0-9.])\Q$ENV{OLD}\E(?![0-9])/$ENV{NEW}/g' "$build/$f"
done

NEW=$new perl -pi -e 's/^const appVersion = "dev"/const appVersion = "$ENV{NEW}"/' "$gofile"
echo "version $old -> $new"
