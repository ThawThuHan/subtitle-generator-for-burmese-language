<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.png">
    <img src="docs/logo.png" alt="ThawBurmeseSub" width="420">
  </picture>
</h1>

Burmese subtitles for English, Chinese and Japanese videos, made on your own computer.

Drop a video (mp4, mkv, mov, webm or avi) on the app and choose its language: English, Chinese
(Mandarin) or Japanese. It writes two subtitle files next to the video: `name.my.srt` in Burmese,
and one in the video's language (`name.en.srt`, `name.zh.srt` or `name.ja.srt`). Any video
player that reads SRT files can show them.

It can also read Burmese subtitles aloud and save a voice-over (see [Voice-over](#voice-over)).

## Download

Get the latest version from [Releases](https://github.com/ThawThuHan/subtitle-generator-for-burmese-language/releases).

| Computer | File |
|---|---|
| Mac with Apple silicon (M1 or newer), macOS 13.3 or newer | `ThawBurmeseSub-…-macos-arm64.dmg` |
| Windows 10 or 11, 64-bit | Coming soon |

The app is not signed by Apple, so macOS asks you to confirm the first time you open it; the
release notes show how. On first start the app offers to download the AI models it needs:
575 MB for speech recognition, plus 7.9 GB for offline translation. After that, offline mode
needs no internet.

When it opens, the app asks GitHub whether a newer version is out and shows a Download link if
there is one. The question carries nothing about you or your videos; without internet the app
skips it.

## How it works

```mermaid
flowchart LR
    V[Video] --> A["ffmpeg<br/>audio"]
    A --> S["Silero VAD<br/>where people speak"]
    S --> W["whisper.cpp<br/>words and times"]
    W --> G[Whole sentences]
    G --> T{Translate}
    T -->|offline| N["Qwen3.5 4B<br/>name list"]
    N --> L["Hy-MT3 7B<br/>in llama.cpp"]
    T -->|online| C["Claude<br/>via Claude Code"]
    L --> O["Subtitles<br/>.my.srt and .en.srt"]
    C --> O
```

1. **Get the audio.** ffmpeg takes the first audio track out of the video as 16 kHz mono WAV,
   the format Whisper expects.
2. **Find the speech.** Silero VAD marks where someone is talking, so music and silence are
   skipped. It can miss voices mixed with loud music, so when it skips long stretches that are
   not quiet, Whisper listens to the whole video once more and the words it hears in those
   stretches are added.
3. **Write down what is said.** whisper.cpp runs OpenAI's Whisper model on the speech and
   returns every word with its start and end time. A word time that falls inside a silence is
   moved back onto the speech, so a subtitle never stays on after someone stops talking or
   appears before they start. Chinese and Japanese are written without spaces, so there each
   piece of text is timed where it is spoken (Whisper's DTW timing), and a short example
   sentence in the language keeps Whisper writing punctuation (and Simplified Chinese).
4. **Rebuild whole sentences.** Whisper cuts speech wherever its 30-second windows fall, often
   in the middle of a sentence. Burmese puts the verb at the end, so half sentences translate
   badly. The words are regrouped into whole sentences at punctuation and at pauses of 1.5
   seconds or more; very long sentences are split where a clause ends.
5. **Translate.** Each sentence is translated as a whole, offline or online (see below).
6. **Lay out the subtitles.** Each sentence becomes one or more subtitles of at most 7 seconds
   and 84 characters (32 for Chinese, 26 for Japanese), and its Burmese translation is spread
   across them in reading order.

Every finished step is saved in a job folder. A stopped or failed video continues where it
stopped, and trying another translation or speech model reuses everything else.

### Offline or online translation

| | Offline | Online with Claude |
|---|---|---|
| Model | Tencent Hy-MT3 7B (Q4_K_M, 5.1 GB), with Qwen3.5 4B (Q4_K_M, 2.7 GB) for the name list, run by llama.cpp | Claude Sonnet, through Claude Code |
| Internet | Only for the one-time model download | Needed |
| What leaves your computer | Nothing | The subtitle text in the video's language only, never the video or audio |
| Cost | Free | Counts toward your Claude plan; no API key needed |
| Burmese style | Spoken (default) or written | Spoken |

Before translating, the app makes a list of the names of people and places in the whole video,
so they stay in English and are spelt the same way throughout, also where speech recognition
misheard them. Offline, a smaller model, Qwen3.5 4B, reads the whole English text and makes the
list; then Hy-MT3 takes its place (one model at a time, to save memory), and the app sends one
sentence at a time to a local llama-server, eight at once. A sentence with a name tells Hy-MT3
how to write it ("Tharia" → Thalia). Online, Claude makes the list itself, and the app runs
`claude -p` with Claude Code's tools turned off and sends 40 sentences per request, so Claude
sees the lines around each one. Online translation needs Claude Code installed and signed in;
the app checks this for you.

In Chinese and Japanese videos, names are written by their sound in Burmese letters (李明 →
လီမင်). Online, Claude's name list keeps one spelling for each name. Offline there is no name
list for these languages yet; Hy-MT3 writes each name by its sound itself.

### Voice-over

The **Voice-over** tab turns a Burmese subtitle file (`name.my.srt`) into an audio file,
`name.my.wav`, next to it. Each sentence starts at its subtitle's time, so the file can be put at
the start of the video in a video editor. The app does not mix it into the video.

- **Google API key.** Google's text-to-speech (`gemini-3.8-flash-tts`) makes the voice, with your
  own key. The app asks for it the first time, checks it with Google and keeps it in the Mac's
  Keychain or Windows Credential Manager. You can change or remove it at any time.
- **Voices.** Charon (the default), Kore and Puck.
- **What leaves your computer.** The Burmese subtitle text only. With a free key, Google may use
  it to improve its products.
- **Cost.** Google charges your key by the length of the speech; see
  [Google's prices](https://ai.google.dev/gemini-api/docs/pricing).
- **Long sentences.** A sentence that doesn't fit its time is spoken rapidly and played up to 1.35
  times as fast. If it is still too long, the next sentence starts a little late, so two never
  sound at once.
- **Time.** In our test, 121 sentences (7 minutes of speech) took 2½ minutes. Google limits how
  many requests a key can make in a minute, so the app sends about ten sentences in each.

Finished sentences are kept: a stopped voice-over continues where it stopped, and after an edit
only the changed sentences are made again.

### Speech recognition: Fast or Accurate

| | Fast (default) | Accurate |
|---|---|---|
| Model | Whisper large-v3-turbo (q5_0, 575 MB) | Whisper large-v3 (q5_0, 1.1 GB) |
| Speed | Quicker | About 2.5 times slower in our test |
| Good for | Clear speech | Movies with music, background noise and accents |

Choose under "Speech recognition" in the app, or with `--asr` on the command line.

## Technology

| Part | Tool |
|---|---|
| App, pipeline and command-line tool | [Go](https://go.dev) 1.26 |
| Desktop window | [Wails](https://github.com/wailsapp/wails) v3: a native window around a web page that calls Go directly |
| Page | TypeScript, built with [Vite](https://vite.dev) |
| Audio extraction | [FFmpeg](https://ffmpeg.org) 9.1, a small LGPL build made for this app that only reads audio |
| Speech detection | [Silero VAD](https://github.com/snakers4/silero-vad) v6.2 |
| Speech recognition | [whisper.cpp](https://github.com/ggml-org/whisper.cpp) 1.9.6 with OpenAI's [Whisper](https://github.com/openai/whisper) models; Metal on Mac, Vulkan or the CPU on Windows |
| Offline translation | [llama.cpp](https://github.com/ggml-org/llama.cpp) b12977 (llama-server) with [Tencent Hy-MT3 7B](https://huggingface.co/tencent/Hy-MT3-7B-GGUF), and [Qwen3.5 4B](https://huggingface.co/unsloth/Qwen3.5-4B-GGUF) for the name list |
| Online translation | [Claude Code](https://claude.com/product/claude-code), using your own Claude login |
| Model downloads | Hugging Face, pinned to exact file versions, checked by SHA-256, resumable |
| Packaging and releases | Wails packaging (DMG), NSIS (Windows installer), GitHub Actions |

ffmpeg, whisper-cli and llama-server are bundled inside the app, so nothing else has to be
installed.

## Where files are kept

- **Subtitles:** next to the video. **Voice-overs:** next to the subtitles.
- **Models, job folders, voice-over sentences and settings:** `~/Library/Application Support/ThawBurmeseSub` on a
  Mac, `%LOCALAPPDATA%\ThawBurmeseSub` on Windows. Each job folder has a `job.log` that shows
  what happened. Version 0.5.0 and earlier, called Burmese Subtitle, used a `BurmeseSubtitle`
  folder; the app moves it to the new name the first time it opens, so nothing is downloaded
  again.

## Command-line tool

`subgen` runs the same steps from a terminal. It finds ffmpeg, whisper-cli and llama-server on
your PATH (on a Mac: `brew install ffmpeg whisper-cpp llama.cpp`).

```sh
go run ./cmd/subgen models pull                                  # speech detection, Fast model, offline translation and name list models
go run ./cmd/subgen models pull --asr whisper-large-v3-q5_0 --mt none   # the Accurate model (and speech detection)
go run ./cmd/subgen run movie.mp4                                # offline translation
go run ./cmd/subgen run --engine claude movie.mp4                # online, with Claude
go run ./cmd/subgen run --asr whisper-large-v3-q5_0 movie.mp4    # Accurate speech recognition
go run ./cmd/subgen run --lang zh movie.mp4                      # a Chinese video (ja: Japanese)
```

`go run ./cmd/subgen run -h` lists every option.

## Building from source

You need Go 1.26, Node.js 22 and Wails:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

The engine (audio, speech recognition, translation, subtitles) is a separate private Go module,
`github.com/ThawThuHan/thawburmesesub-engine`, so building needs access to that repository.
Tell Go it is private; it then downloads it with your own GitHub login (if it says the
repository is not found, run `gh auth setup-git` first):

```sh
go env -w GOPRIVATE=github.com/ThawThuHan/thawburmesesub-engine
```

To work on the engine and the app together, put the engine's folder beside this one and point
`go.mod` at it while you work:

```sh
git clone https://github.com/ThawThuHan/thawburmesesub-engine ../thawburmesesub-engine
go mod edit -replace github.com/ThawThuHan/thawburmesesub-engine=../thawburmesesub-engine
```

Don't commit `go.mod` with that line: GitHub Actions has no `../thawburmesesub-engine`. Once the
engine changes are pushed and tagged, switch back to the published engine:

```sh
go mod edit -dropreplace github.com/ThawThuHan/thawburmesesub-engine
go get github.com/ThawThuHan/thawburmesesub-engine@vX.Y.Z   # the engine's new tag
```

On a Mac (Apple silicon):

```sh
scripts/sidecars/build-darwin.sh                        # bundled ffmpeg, whisper-cli, llama-server (needs Xcode tools and CMake)
cd app
wails3 task darwin:package:dmg REQUIRE_SIDECARS=true    # → app/bin/ThawBurmeseSub.dmg
```

Without the first step, the app uses ffmpeg, whisper-cpp and llama.cpp from Homebrew instead.
In `app/`, `wails3 dev` runs the app with live reload.

Tests: `go test ./... github.com/ThawThuHan/thawburmesesub-engine/...` at the top of the
repository tests this app and the engine. `scripts/sidecars/smoke-test.sh
dist/sidecars/darwin-arm64` checks the bundled programs with tiny test models.

Releases: pushing a version tag such as `v0.3.0` makes GitHub Actions build and test the
bundled programs, the DMG and the Windows installer, then publish them as a release
([release.yml](.github/workflows/release.yml)). The workflow downloads the engine with a
read-only token saved as the repository secret `ENGINE_TOKEN`.

## Project layout

```
app/                 desktop app: Go service, TypeScript page (app/frontend), packaging (app/build)
cmd/subgen/          command-line tool
internal/appdirs/    where models, job folders and settings are kept
internal/update/     checks GitHub for a newer release
scripts/sidecars/    builds the bundled ffmpeg, whisper-cli and llama-server
docs/PLAN.md         plan and decisions
```

The engine, in its own repository (`github.com/ThawThuHan/thawburmesesub-engine`):

```
audio/      ffmpeg: video → 16 kHz WAV
asr/        whisper-cli: speech → timed words, word times kept on the speech
subtitle/   words → sentences → subtitles, Burmese text spread across them
translate/  offline (llama-server + Hy-MT3) and online (Claude Code) translation
pipeline/   runs the steps, progress, the job-folder cache
engine/     shared by the app and the command line: checks models and tools, runs a video
models/     the model list (models.json), downloads with resume and SHA-256 check
srt/        SRT files
voice/      Burmese subtitles → voice-over, with Google's text-to-speech
```

## License

This app's code is released under the [Apache License 2.0](LICENSE).

The programs bundled with it and the models it downloads keep their own licenses:

| Component | License |
|---|---|
| FFmpeg (bundled, LGPL build) | LGPL 2.1 or later |
| whisper.cpp, llama.cpp (bundled) | MIT |
| Whisper large-v3 and large-v3-turbo models | MIT |
| Silero VAD model | MIT |
| Hy-MT3 7B model | Apache 2.0 |
| Qwen3.5 4B model | Apache 2.0 |
| Wails | MIT |

The bundled programs' license texts are inside the app, in `Contents/Helpers/licenses` on a Mac.
