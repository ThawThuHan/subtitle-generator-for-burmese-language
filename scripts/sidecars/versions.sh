# Pinned versions of the programs bundled inside the app (the "sidecars"), with the SHA-256 of
# every download. Change a version only together with its checksum, after trying the app with
# it. Read by the bash scripts here (source) and by build-windows.ps1 (KEY=VALUE lines only).

# ffmpeg: built from source as a small LGPL build that only reads audio (build-ffmpeg.sh)
FFMPEG_VERSION=9.1
FFMPEG_SHA256=1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433

# whisper.cpp: built from source (upstream publishes no whisper-cli for macOS or Vulkan)
WHISPER_VERSION=1.9.6
WHISPER_SHA256=7ab15dc88022d2425ad94dcffd8abbf1b6d7018089b4e48d6b40780738e0b445

# llama.cpp: upstream release builds (Metal on macOS; Vulkan with CPU fallback on Windows)
LLAMA_TAG=b12977
LLAMA_MACOS_ARM64_SHA256=3eca6041c3a4e1a42c56136c34b88c55f5dc52028b8947f3e688548de1d7b1c9
LLAMA_WIN_VULKAN_X64_SHA256=7eb25d19b6279242eadcd6bca45a1ffb2660b7de7fe074014ae6e2dc739c511f
# The Windows zip has no LICENSE; this is the same file the macOS tarball carries.
LLAMA_LICENSE_SHA256=94f29bbed6a22c35b992c5c6ebf0e7c92f13b836b90f36f461c9cf2f0f1d010d

# Oldest macOS the bundled programs run on (llama.cpp's release builds need 13.3)
MACOS_MIN=13.3

# Vulkan SDK used to build whisper.cpp for Windows (same as llama.cpp's release builds)
VULKAN_SDK_VERSION=1.4.357.0
