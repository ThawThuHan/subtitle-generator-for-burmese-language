# Shared helpers for the sidecar build scripts (bash). Downloads are cached in
# dist/sidecars/cache and checked against the SHA-256 in versions.sh.

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
. "$repo/scripts/sidecars/versions.sh"
cache=${SIDECARS_CACHE:-$repo/dist/sidecars/cache}
work_root=${SIDECARS_WORK:-$repo/dist/sidecars/work}
mkdir -p "$cache" "$work_root"

log() { printf '\n==> %s\n' "$*" >&2; }

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

# fetch URL SHA256 NAME: download into the cache once and check the checksum. Prints the path.
fetch() {
	local url=$1 want=$2 file=$cache/$3
	if [[ ! -f $file ]] || [[ $(sha256_of "$file") != "$want" ]]; then
		log "download $url"
		curl -fsSL --retry 3 -o "$file.part" "$url"
		mv "$file.part" "$file"
	fi
	local got
	got=$(sha256_of "$file")
	if [[ $got != "$want" ]]; then
		rm -f "$file"
		echo "checksum mismatch for $url: got $got, want $want" >&2
		return 1
	fi
	echo "$file"
}

# fresh_dir DIR: an empty folder.
fresh_dir() {
	rm -rf "$1"
	mkdir -p "$1"
}

jobs() {
	if command -v nproc >/dev/null 2>&1; then nproc; else sysctl -n hw.ncpu; fi
}
