#!/usr/bin/env bash
# Builds a small ffmpeg that does only what the app asks of it (the engine's audio package):
# read the first audio track of an mp4, mov, mkv, webm or avi file and write 16 kHz mono WAV.
# LGPL: no GPL parts and no outside libraries, so the binary needs nothing but the operating
# system.
#
#   build-ffmpeg.sh darwin-arm64  OUT_DIR   (on macOS, Apple silicon)
#   build-ffmpeg.sh windows-amd64 OUT_DIR   (on Linux with mingw-w64 and a native gcc,
#                                            which ffmpeg's build tools need: a static ffmpeg.exe)
#
# Writes OUT_DIR/ffmpeg[.exe] and OUT_DIR/licenses/ffmpeg-*.
set -euo pipefail
. "$(dirname "$0")/lib.sh"

target=${1:?target: darwin-arm64 or windows-amd64}
out=${2:?output folder}
mkdir -p "$out/licenses"

tarball=$(fetch "https://ffmpeg.org/releases/ffmpeg-$FFMPEG_VERSION.tar.xz" "$FFMPEG_SHA256" "ffmpeg-$FFMPEG_VERSION.tar.xz")
work=$work_root/ffmpeg-$target
fresh_dir "$work"
tar -xJf "$tarball" -C "$work"
src=$work/ffmpeg-$FFMPEG_VERSION

flags=(
	--disable-everything --disable-autodetect --disable-network
	--disable-doc --disable-debug --disable-ffplay --disable-ffprobe
	--disable-avdevice --disable-swscale
	--enable-static --disable-shared --enable-small
	--enable-protocol=file,pipe
	--enable-demuxer=mov,matroska,avi,wav,mp3,aac,ogg,flac,mpegts
	--enable-parser=aac,aac_latm,ac3,mpegaudio,opus,vorbis,flac,dca,mlp,h264,hevc,vp8,vp9,av1,mpeg4video,mpegvideo
	--enable-decoder=aac,aac_fixed,aac_latm,mp1,mp1float,mp2,mp2float,mp3,mp3float,opus,vorbis,ac3,ac3_fixed,eac3,flac,alac,dca,truehd,mlp,wmav1,wmav2,wmapro,adpcm_ima_wav,adpcm_ima_qt,adpcm_ms
	--enable-decoder=pcm_s8,pcm_u8,pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,pcm_s32be,pcm_f32le,pcm_f32be,pcm_f64le,pcm_f64be,pcm_alaw,pcm_mulaw
	--enable-encoder=pcm_s16le
	--enable-muxer=wav
	--enable-filter=aresample,aformat,anull
	--enable-swresample
)
case $target in
darwin-arm64)
	flags+=(--cc=clang --arch=arm64 --target-os=darwin
		--extra-cflags="-mmacosx-version-min=$MACOS_MIN" --extra-ldflags="-mmacosx-version-min=$MACOS_MIN")
	exe=ffmpeg
	;;
windows-amd64)
	flags+=(--enable-cross-compile --target-os=mingw32 --arch=x86_64 --cross-prefix=x86_64-w64-mingw32-
		--extra-ldflags=-static --disable-x86asm)
	exe=ffmpeg.exe
	;;
*)
	echo "unknown target $target" >&2
	exit 2
	;;
esac

log "configure ffmpeg $FFMPEG_VERSION for $target"
(cd "$src" && ./configure "${flags[@]}" >"$work/configure.log" 2>&1) || {
	tail -30 "$work/configure.log" >&2
	exit 1
}
if grep -q "did not match anything" "$work/configure.log"; then
	grep "did not match anything" "$work/configure.log" >&2
	echo "a component name above is wrong for ffmpeg $FFMPEG_VERSION" >&2
	exit 1
fi
log "build ffmpeg"
make -C "$src" -j"$(jobs)" "$exe" >"$work/make.log" 2>&1 || {
	tail -30 "$work/make.log" >&2
	exit 1
}

cp "$src/$exe" "$out/$exe"
cp "$src/COPYING.LGPLv2.1" "$out/licenses/ffmpeg-COPYING.LGPLv2.1"
{
	echo "ffmpeg $FFMPEG_VERSION, LGPL 2.1 or later."
	echo "Source: https://ffmpeg.org/releases/ffmpeg-$FFMPEG_VERSION.tar.xz (SHA-256 $FFMPEG_SHA256)"
	echo "Built by scripts/sidecars/build-ffmpeg.sh with: ./configure ${flags[*]}"
} >"$out/licenses/ffmpeg-README.txt"
log "ffmpeg → $out/$exe"
