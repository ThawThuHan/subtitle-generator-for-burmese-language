# Builds the programs bundled with the Windows app (x64) into dist\sidecars\windows-amd64
# (or -Out):
#
#   ffmpeg.exe                 from build-ffmpeg.sh windows-amd64 (cross-built on Linux): -FFmpegDir
#   whisper\whisper-cli.exe    whisper.cpp from source: Vulkan GPU + CPU variants, chosen at run time
#   llama\llama-server.exe     llama.cpp release build (Vulkan GPU + CPU variants)
#   licenses\                  the licenses that come with them
#
# Both whisper\ and llama\ get the Microsoft C++ runtime DLLs, so a clean PC needs nothing
# installed. If a PC has no Vulkan driver, the GPU part fails to load and the CPU is used.
#
# Needs Visual Studio C++ tools, LLVM (clang), Ninja, CMake and the Vulkan SDK; run it in a
# Developer PowerShell (in CI: after ilammy/msvc-dev-cmd).
param(
    [Parameter(Mandatory = $true)][string]$FFmpegDir,
    [string]$Out = ""
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$repo = (Resolve-Path "$PSScriptRoot\..\..").Path
if (-not $Out) { $Out = "$repo\dist\sidecars\windows-amd64" }
$v = @{}
foreach ($line in Get-Content "$PSScriptRoot\versions.sh") {
    if ($line -match '^\s*([A-Z0-9_]+)=(\S+)') { $v[$Matches[1]] = $Matches[2] }
}
$cache = if ($env:SIDECARS_CACHE) { $env:SIDECARS_CACHE } else { "$repo\dist\sidecars\cache" }
$workRoot = if ($env:SIDECARS_WORK) { $env:SIDECARS_WORK } else { "$repo\dist\sidecars\work" }
New-Item -ItemType Directory -Force -Path $cache, $workRoot | Out-Null

function Log($msg) { Write-Host "`n==> $msg" }

function Fresh($dir) {
    if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
}

# Download once into the cache and check the SHA-256 (PowerShell's -ne ignores case).
function Fetch($url, $sha, $name) {
    $file = Join-Path $cache $name
    if (-not (Test-Path $file) -or (Get-FileHash $file -Algorithm SHA256).Hash -ne $sha) {
        Log "download $url"
        & curl.exe -fsSL --retry 3 -o "$file.part" $url
        if ($LASTEXITCODE) { throw "download failed: $url" }
        Move-Item -Force "$file.part" $file
    }
    $got = (Get-FileHash $file -Algorithm SHA256).Hash
    if ($got -ne $sha) { Remove-Item $file; throw "checksum mismatch for ${url}: got $got, want $sha" }
    return $file
}

function Run($what) {
    if ($LASTEXITCODE) { throw "$what failed (exit $LASTEXITCODE)" }
}

Fresh $Out
New-Item -ItemType Directory -Force -Path "$Out\whisper", "$Out\llama", "$Out\licenses" | Out-Null

# ffmpeg (built on Linux by build-ffmpeg.sh)
Copy-Item "$FFmpegDir\ffmpeg.exe" $Out
Copy-Item "$FFmpegDir\licenses\*" "$Out\licenses"

# whisper.cpp
$wv = $v.WHISPER_VERSION
$tar = Fetch "https://github.com/ggml-org/whisper.cpp/archive/refs/tags/v$wv.tar.gz" $v.WHISPER_SHA256 "whisper.cpp-$wv.tar.gz"
$work = "$workRoot\whisper-windows-amd64"
Fresh $work
# Windows' own tar: Git's GNU tar, if first on PATH, reads "C:" as a remote host.
& "$env:SystemRoot\System32\tar.exe" -xzf $tar -C $work; Run "extract whisper.cpp"
$src = "$work\whisper.cpp-$wv"
$toolchain = "$src/cmake/x64-windows-llvm.cmake".Replace('\', '/') # CMake wants forward slashes
Log "build whisper.cpp $wv (Vulkan + CPU variants)"
# Clang 22 rejects whisper.cpp's _mm_prefetch(&block + n) calls on Windows, where the function
# takes a char pointer: harmless (a cache hint), so that one check goes back to being a warning.
& cmake -S $src -B "$work\build" -G "Ninja Multi-Config" `
    -D CMAKE_TOOLCHAIN_FILE="$toolchain" `
    "-DCMAKE_C_FLAGS=-Wno-error=incompatible-pointer-types" `
    -DBUILD_SHARED_LIBS=ON -DGGML_NATIVE=OFF -DGGML_BACKEND_DL=ON -DGGML_CPU_ALL_VARIANTS=ON `
    -DGGML_VULKAN=ON -DGGML_OPENMP=OFF `
    -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF -DWHISPER_BUILD_EXAMPLES=ON -DWHISPER_SDL2=OFF
Run "cmake configure (whisper.cpp)"
& cmake --build "$work\build" --config Release -j $env:NUMBER_OF_PROCESSORS
Run "cmake build (whisper.cpp)"
$bin = "$work\build\bin\Release"
Copy-Item "$bin\whisper-cli.exe" "$Out\whisper"
Copy-Item "$bin\*.dll" "$Out\whisper"
foreach ($need in 'whisper.dll', 'ggml.dll', 'ggml-base.dll', 'ggml-vulkan.dll', 'ggml-cpu-x64.dll') {
    if (-not (Test-Path "$Out\whisper\$need")) { throw "whisper.cpp build has no $need" }
}
Copy-Item "$src\LICENSE" "$Out\licenses\whisper.cpp-LICENSE"

# llama.cpp release build: llama-server and the libraries it loads
$tag = $v.LLAMA_TAG
$zip = Fetch "https://github.com/ggml-org/llama.cpp/releases/download/$tag/llama-$tag-bin-win-vulkan-x64.zip" $v.LLAMA_WIN_VULKAN_X64_SHA256 "llama-$tag-bin-win-vulkan-x64.zip"
$work = "$workRoot\llama-windows-amd64"
Fresh $work
Expand-Archive -Path $zip -DestinationPath $work
Log "collect llama-server ($tag)"
foreach ($f in 'llama-server.exe', 'llama-server-impl.dll', 'llama-common.dll', 'mtmd.dll', 'llama.dll',
    'ggml.dll', 'ggml-base.dll', 'ggml-vulkan.dll', 'libomp.dll') {
    if (-not (Test-Path "$work\$f")) { throw "llama.cpp release has no $f" }
    Copy-Item "$work\$f" "$Out\llama"
}
Copy-Item "$work\ggml-cpu-*.dll" "$Out\llama"
# The Windows zip carries no LICENSE of its own: take it from the source at the same tag.
$license = Fetch "https://raw.githubusercontent.com/ggml-org/llama.cpp/$tag/LICENSE" $v.LLAMA_LICENSE_SHA256 "llama.cpp-$tag-LICENSE"
Copy-Item $license "$Out\licenses\llama.cpp-LICENSE"
Copy-Item "$work\LICENSE-LLVM-OpenMP" "$Out\licenses\LLVM-OpenMP-LICENSE"

# Microsoft C++ runtime, from Visual Studio's redistributable folder (app-local deployment)
$crt = Get-ChildItem -Directory "$env:VCToolsRedistDir\x64" -Filter 'Microsoft.VC*.CRT' | Select-Object -First 1
if (-not $crt) { throw "Visual C++ redistributable not found under VCToolsRedistDir ($env:VCToolsRedistDir)" }
foreach ($dll in 'vcruntime140.dll', 'vcruntime140_1.dll', 'msvcp140.dll') {
    Copy-Item "$($crt.FullName)\$dll" "$Out\whisper"
    Copy-Item "$($crt.FullName)\$dll" "$Out\llama"
}

@(
    "ffmpeg $($v.FFMPEG_VERSION) (LGPL build, see licenses\ffmpeg-README.txt)"
    "whisper.cpp $wv (Vulkan + CPU)"
    "llama.cpp $tag (release build, Vulkan + CPU)"
    "Microsoft Visual C++ runtime from $($crt.Name)"
    "Windows 10 or newer, x64"
) | Set-Content "$Out\VERSIONS.txt"
Log "done: $Out"
Get-ChildItem -Recurse $Out | Measure-Object -Property Length -Sum | ForEach-Object { "{0:N0} MB" -f ($_.Sum / 1MB) }
