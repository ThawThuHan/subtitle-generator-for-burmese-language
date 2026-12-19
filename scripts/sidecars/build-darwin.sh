#!/usr/bin/env bash
# Builds the programs bundled inside the macOS app (Apple silicon), into
# dist/sidecars/darwin-arm64 (or the folder given):
#
#   ffmpeg                    small LGPL build from source (build-ffmpeg.sh)
#   whisper/whisper-cli       whisper.cpp from source: Metal, one self-contained file
#   llama/llama-server        llama.cpp release build (Metal) with the libraries it needs
#   licenses/                 the licenses that come with them
#
# The app's packaging copies this folder to ThawBurmeseSub.app/Contents/Helpers.
set -euo pipefail
. "$(dirname "$0")/lib.sh"

out=${1:-$repo/dist/sidecars/darwin-arm64}
fresh_dir "$out"
mkdir -p "$out/whisper" "$out/llama" "$out/licenses"

"$repo/scripts/sidecars/build-ffmpeg.sh" darwin-arm64 "$out"

# whisper.cpp
tarball=$(fetch "https://github.com/ggml-org/whisper.cpp/archive/refs/tags/v$WHISPER_VERSION.tar.gz" "$WHISPER_SHA256" "whisper.cpp-$WHISPER_VERSION.tar.gz")
work=$work_root/whisper-darwin-arm64
fresh_dir "$work"
tar -xzf "$tarball" -C "$work"
src=$work/whisper.cpp-$WHISPER_VERSION
log "build whisper.cpp $WHISPER_VERSION"
cmake -S "$src" -B "$work/build" -DCMAKE_BUILD_TYPE=Release \
	-DCMAKE_OSX_ARCHITECTURES=arm64 -DCMAKE_OSX_DEPLOYMENT_TARGET="$MACOS_MIN" \
	-DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DGGML_METAL=ON -DGGML_METAL_EMBED_LIBRARY=ON \
	-DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF -DWHISPER_BUILD_EXAMPLES=ON -DWHISPER_SDL2=OFF \
	>"$work/cmake.log" 2>&1 || {
	tail -30 "$work/cmake.log" >&2
	exit 1
}
cmake --build "$work/build" --config Release --target whisper-cli -j"$(jobs)" >"$work/build.log" 2>&1 || {
	tail -30 "$work/build.log" >&2
	exit 1
}
cp "$work/build/bin/whisper-cli" "$out/whisper/"
cp "$src/LICENSE" "$out/licenses/whisper.cpp-LICENSE"
cp "$src/samples/jfk.wav" "$work/jfk.wav" # used by smoke-test.sh

# llama.cpp: llama-server and the libraries it loads (found by following its links)
tarball=$(fetch "https://github.com/ggml-org/llama.cpp/releases/download/$LLAMA_TAG/llama-$LLAMA_TAG-bin-macos-arm64.tar.gz" "$LLAMA_MACOS_ARM64_SHA256" "llama-$LLAMA_TAG-bin-macos-arm64.tar.gz")
work=$work_root/llama-darwin-arm64
fresh_dir "$work"
tar -xzf "$tarball" -C "$work"
rel=$work/llama-$LLAMA_TAG
log "collect llama-server ($LLAMA_TAG)"
needed=(llama-server)
seen=" "
while ((${#needed[@]})); do
	f=${needed[0]}
	needed=("${needed[@]:1}")
	[[ $seen == *" $f "* ]] && continue
	seen+="$f "
	cp -a "$rel/$f" "$out/llama/"
	if [[ -L $rel/$f ]]; then # libfoo.1.dylib -> libfoo.1.2.0.dylib
		needed+=("$(readlink "$rel/$f")")
	fi
	while read -r dep; do
		needed+=("$dep")
	done < <(otool -L "$rel/$f" | awk '/@rpath\//{sub("@rpath/", "", $1); print $1}')
done
cp "$rel/LICENSE" "$out/licenses/llama.cpp-LICENSE"

{
	echo "ffmpeg $FFMPEG_VERSION (LGPL build, see licenses/ffmpeg-README.txt)"
	echo "whisper.cpp $WHISPER_VERSION (Metal)"
	echo "llama.cpp $LLAMA_TAG (release build, Metal)"
	echo "macOS $MACOS_MIN or newer, Apple silicon"
} >"$out/VERSIONS.txt"
xattr -cr "$out" 2>/dev/null || true
log "done: $out"
du -sh "$out"/* >&2
