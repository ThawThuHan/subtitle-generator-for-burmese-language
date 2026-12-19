#!/usr/bin/env bash
# Checks a sidecar folder (from build-darwin.sh or the Windows build) by running its programs
# through the app's own code (TestBundledTools in the engine module's engine package, the
# version go.mod asks for, or the local folder with a go.work): ffmpeg reads whisper.cpp's
# 11-second jfk.wav, whisper-cli transcribes it with voice detection using the tiny English
# model, and llama-server starts with a 1 MB test model. Runs on macOS and in Git Bash on
# Windows.
#
#   smoke-test.sh SIDECARS_DIR [--no-gpu]
set -euo pipefail
. "$(dirname "$0")/lib.sh"

dir=${1:?sidecar folder}
[[ ${2:-} == --no-gpu ]] && export SMOKE_NO_GPU=1

# Windows: Go wants C:/... paths, not Git Bash's /c/...
native() {
	if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else echo "$1"; fi
}

whisper_src=$(fetch "https://github.com/ggml-org/whisper.cpp/archive/refs/tags/v$WHISPER_VERSION.tar.gz" "$WHISPER_SHA256" "whisper.cpp-$WHISPER_VERSION.tar.gz")
work=$work_root/smoke
fresh_dir "$work"
tar -xzf "$whisper_src" -C "$work" "whisper.cpp-$WHISPER_VERSION/samples/jfk.wav"

SIDECARS_DIR=$(native "$(cd "$dir" && pwd)")
export SIDECARS_DIR
SMOKE_WAV=$(native "$work/whisper.cpp-$WHISPER_VERSION/samples/jfk.wav")
export SMOKE_WAV
SMOKE_WHISPER_MODEL=$(native "$(fetch https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-tiny.en.bin 921e4cf8686fdd993dcd081a5da5b6c365bfde1162e72b08d75ac75289920b1f ggml-tiny.en.bin)")
export SMOKE_WHISPER_MODEL
SMOKE_VAD_MODEL=$(native "$(fetch https://huggingface.co/ggml-org/whisper-vad/resolve/9ffd54a1e1ee413ddf265af9913beaf518d1639b/ggml-silero-v6.2.0.bin 2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987 ggml-silero-v6.2.0.bin)")
export SMOKE_VAD_MODEL
SMOKE_LLAMA_MODEL=$(native "$(fetch https://huggingface.co/ggml-org/models/resolve/main/tinyllamas/stories260K.gguf 270cba1bd5109f42d03350f60406024560464db173c0e387d91f0426d3bd256d stories260K.gguf)")
export SMOKE_LLAMA_MODEL

log "smoke test: $SIDECARS_DIR"
cd "$repo"
go test github.com/ThawThuHan/thawburmesesub-engine/engine -run '^TestBundledTools$' -count=1 -v
