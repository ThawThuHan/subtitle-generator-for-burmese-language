# Implementation plan

Source: PRD "Video subtitle generator PRD (English → မြန်မာ)" (Claude Doc).
Work proceeds one milestone at a time; each milestone ends at its exit check before the next starts.

## Layout

```
cmd/subgen/            M0 CLI (kept afterwards as a debug/bench tool)
internal/appdirs/      data folder (models, jobs, settings); moves the old BurmeseSubtitle folder
internal/update/       update check against this repo's GitHub releases
app/ (M1)              Wails v3 desktop app: Service (Go, bound to the page) + vanilla TS page in app/frontend
```

The engine, `github.com/ThawThuHan/thawburmesesub-engine` (its own private repo since M5 Part 1,
2026-12-20; before that these were `internal/` packages here):

```
models/                models.json manifest (embedded), paths, download + resume + SHA-256 (F7)
audio/                 ffmpeg → 16 kHz mono WAV, duration + progress (F2)
asr/                   whisper-cli runner (+ Silero VAD), word timestamps, JSON parser, progress (F3)
subtitle/              words → sentences (translation units) → cues; Burmese text spread over cues (F15)
translate/             two engines (F4): offline = llama-server + Hy-MT3, one sentence per request;
                       online = Claude through the Claude Code CLI (`claude -p`), 40-sentence batches with context
srt/                   SRT writer, UTF-8, optional BOM (F5)
pipeline/              job orchestration, stage progress + ETA, cancel, job-folder cache (F6, reliability)
engine/                shared by CLI and app: checks models/tools, finds tools from a GUI launch, keeps the
                       offline model loaded across videos, runs one video with the chosen engine
internal/proc/         starting and stopping the programs (used only inside the engine)
```

The pipeline depends on small interfaces (extract / transcribe / translate / batch-translate), so M1's Wails
app reuses the M0 code unchanged and tests run without the real binaries.

## Translation engines (decided 2026-12-16)

The user wants a switch between an **offline** and an **online** translator:

| | Offline (`--engine local`, default) | Online (`--engine claude`) |
|---|---|---|
| Model | Hy-MT3-7B GGUF on llama-server | Claude (`--claude-model sonnet` default, `opus` for best quality) |
| Auth / cost | none | the user's Claude Code login; no API key, uses their Claude plan |
| What leaves the machine | nothing | the English transcript text (never video or audio) |
| Request shape | one sentence per request, 8 in parallel (4 until 2026-12-19) | 40 consecutive sentences per request + 3 of context each side, 3 in parallel |
| Style | `--style spoken` (default) or `written`, or a custom description | always spoken (set in its prompt) |

Style switch (decided 2026-12-17): offline only. Spoken = polite colloquial (တယ်, ပါတယ်, ကျွန်တော်/ကျွန်မ,
viewer ခင်ဗျား/ရှင်, never ငါ/မင်း); written = formal literary (သည်, ၏, မည်, viewer သင်). Claude keeps its
fixed spoken style: letting it choose freely could mix styles within one video, since every 40-sentence
batch is a separate request. Each style has its own translation cache (`mt-<model>-<style>-<hash>.json`).

Hy-MT3-7B on the sample clip (121 sentences, 2026-12-17):

| | No style (before) | `spoken` | `written` |
|---|---|---|---|
| Spoken endings only | 60% | 81% | 0% |
| Literary endings only | 16% | 0% | 91% |
| ငါ / မင်း | 9 / 5 | 1 / 0 (a quoted customer, correct) | 0 / 0 |
| Translate time | 3m58s | 4m03s | 4m37s |

The rest are sentences with neither marker, or false hits in my counter (သော inside သောက်, သည် inside
သည်းခံ). Spoken: "You were right." → ခင်ဗျားပြောတာ မှန်တယ် (was မင်းမှန်တယ်), polite ending ပါ ခင်ဗျား.
Written: သင်သည် မှန်ကန်ခဲ့ပါသည်, ကျွန်တော်သည် … ဝယ်ယူခဲ့ပါသည်. Minor glitches remain (မှာပါတယ်).

Hy-MT3-1.8B is dropped: the user found its Burmese unusable. This changes three PRD statements:
Goal 2 (no internet after download) and Goal 3 (open-weight models only) now hold only in offline mode,
and the Privacy NFR holds fully only offline. Online mode is opt-in.

How the online engine calls Claude Code: `claude -p --output-format json --model M --system-prompt-file F
--json-schema S --tools "" --setting-sources "" --strict-mcp-config --no-session-persistence
--disable-slash-commands`, run in an empty folder, English lines as JSON on stdin. The child environment
drops `ANTHROPIC_API_KEY` (forces the subscription login) and `CLAUDECODE`. `--bare` cannot be used: it
accepts only API-key auth. The answer must contain exactly one translation per line id; a bad answer is
retried, then the batch is split in half.

## M0 — Spike (Go CLI)

- [x] Go module + packages above (no Wails yet)
- [x] `models.json` pinned to Hugging Face commit + size + SHA-256
- [x] `subgen models pull` (resumable download, checksum verify) — resume verified on a real HF download
- [x] `subgen run <video>` → `<name>.en.srt`, `<name>.my.srt` next to the video
- [x] Per-stage timing, real-time factor, projected time for a 1-hour video
- [x] ASR result cached per job, so translation models can be compared without re-running Whisper (`--mt`)
- [x] Unit tests for every package (ffmpeg test runs the real binary when installed)
- [x] End-to-end run on the sample clip with Hy-MT3-1.8B (dropped) and Claude Sonnet / Opus
- [x] Online engine: `--engine claude` through Claude Code, no API key
- [x] End-to-end run with Hy-MT3-7B (default and spoken style)
- Exit (needs the user): read the Burmese SRT, pick the offline model (Hy-MT3-7B or MiLMMT-46) and the
  default Claude model, confirm the 1-hour time

Dev tools for M0 come from Homebrew (ffmpeg 9.1, whisper-cpp 1.9.6, llama.cpp b12977). Pinned sidecar builds come in M2.

### M0 usage

```sh
go build -o bin/subgen ./cmd/subgen
bin/subgen models pull                              # VAD + Whisper + Hy-MT3-7B (--mt none: online only)
scripts/make-sample-video.sh /tmp/tea.mp4           # synthetic English clip (macOS `say`)
bin/subgen run /tmp/tea.mp4                         # offline, spoken style: writes tea.en.srt + tea.my.srt
bin/subgen run --style written /tmp/tea.mp4         # offline, formal written style (reuses cached ASR)
bin/subgen run --engine claude /tmp/tea.mp4         # online: Claude via Claude Code (reuses cached ASR)
bin/subgen run --engine claude --claude-model opus --out-dir /tmp/opus /tmp/tea.mp4
bin/subgen run --fresh /tmp/tea.mp4                 # full benchmark, no cache
```

### M0 findings so far (MacBook M3 Pro, 36 GB)

- Whisper large-v3-turbo-q5_0 + Silero VAD on Metal: 20.6 s for 6:36 of audio (warm) → ~3 min per hour of video.
  First run after install adds Metal shader compilation (29 s total).
- 73% of Whisper segments end mid-sentence (e.g. "…why a simple cup can mean so" | "much to so many people.").
  This is the SVO→SOV risk in the PRD; F15 (sentence regrouping) is the fix.
- End to end with Hy-MT3-1.8B (sample clip 6:36, 64 segments, `-np 4`): extract 0.2 s, transcribe 28 s,
  translate 52 s, model load 0.8 s → real-time factor 0.20 → **~12 min per 1-hour video** (target: ≤ 60 min).
- Hy-MT3-1.8B quality (first read, to be confirmed by a native reader): gist is understandable, but roughly
  a quarter of the cues have a meaning error ("out of focus" → "not paying attention", "still awake at 2" →
  "not yet awake at 2 pm", "black tea" → ချိုင့်ဆီ), plus fragments from mid-sentence splits, and the speaker's
  pronoun drifts between ကျွန်တော် / ကျွန်မ / ငါ because every segment is translated alone.
- Style instruction works (open question answered for 1.8B): README "Style" template with
  `--style "colloquial spoken Burmese …"` → cues in literary-only register 18% → 0%, spoken 54% → 82%.
  It fixes register, not meaning errors.
- Claude via Claude Code (same 64 segments, cached ASR):
  - Sonnet: 54 s (2 batches in parallel, ~8k output tokens) → ~8 min translation per 1-hour video.
  - Opus: 1m56s (~20k output tokens) → ~18 min per 1-hour video.
  - Both fix the 1.8B meaning errors ("out of focus" → ဖိုကတ်စ်လွဲနေတယ်, "still awake at 2" → ည ၂ နာရီထိ
    မအိပ်နိုင်ရင်), keep one voice (ကျွန်တော်), 0% literary register, and use neighbouring lines: the verb of a
    split sentence moves to the line where it ends, and "she laughed" on the next line gives လယ်သမားမ.
  - Opus is more accurate: it recovers Whisper mishearings ("cheat box" → ဈေးပေါတဲ့, "brews" → ပွန်းပဲ့),
    uses proper terms (သမဝါယမအသင်း for cooperative), and keeps each line's content on its own line more often.
- Hy-MT3-7B offline (same 64 segments, `-np 4`, ~13 tokens/s per slot): translate 4m13s → with Whisper
  **~42 min per 1-hour video** (under the 60-min target, 5× slower than Claude Sonnet).
  - Much better than 1.8B: "still awake at 2" → ည ၂ နာရီမှာ … အိပ်မပျော်သေး, tea names right, consistent ကျွန်တော်.
  - Still: split lines stay fragments ("The plant is called" → အပင်ကို ခေါ်သည်မှာ), some word-sense errors,
    15% literary register.
  - With `--style` (spoken): literary 15% → 0%, and that run also got "out of focus" and "black tea" right,
    but it switched to intimate ငါ / မင်း towards the viewer; the style text needs a politeness cue.
    Output varies between runs (temperature 0.7).
  - Verdict: usable for the gist offline; F15 (sentence regrouping) is the main fix left for offline quality.
- Homebrew's ffmpeg 9.1 has no libass (`subtitles` filter missing): M2 burn-in needs its own ffmpeg build.
- Download speed here was ~1 MB/s, so first-run download of the 7B set (~5.7 GB) takes ~1.5 h: resume + manual import (F7) matter.

## F15 — Sentence regrouping (pulled forward from M3, decided 2026-12-16)

The user chose to keep Hy-MT3-7B offline and Sonnet online, and to fix mid-sentence splits first, the 7B's
biggest weakness. How it works now:

1. Whisper runs with `-ml 1 -sow`: one segment per word, punctuation attached, timed against the original
   video (VAD included). Same speed as before. Cached in the job folder as `words.json` (version 2); the
   old `segments.json` is ignored.
2. `subtitle.Group` cuts words into sentences at `. ? ! …` (not after Mr./Dr./e.g./initials) and at pauses
   ≥ 1.5 s. A sentence over 15 s or 200 characters is split at the best clause boundary
   (punctuation, conjunction, pause; never after an article or preposition). A sentence under 1.5 s joins its
   neighbour when both fit one cue, so "You were right." is not a flash of its own.
3. Each unit (sentence) is translated whole: one request per sentence offline, 40 per batch online.
   The translation cache is keyed by sentence text.
4. Display: a unit longer than 7 s or 84 characters (2 × 42) is shown as several English cues, cut at the
   same kind of boundary, preferring a cut where both halves fit. The Burmese sentence is spread over the
   same cues in proportion to their duration, cut at `။`, `၊`, a space after a clause particle
   (ပြီး, လို့, ရင်, တော့, ပေမဲ့, အခါ …), any space, or else a syllable boundary (never inside a stacked
   consonant or a number). Burmese word order differs, so a Burmese cue is not a word-for-word match of
   its English cue, but the sentence reads correctly across them.
   Cues shorter than 1 s are extended into the gap after them.

Results with Hy-MT3-7B (2026-12-17):

| Sample clip 6:36 | Before (Whisper segments) | After (sentences) |
|---|---|---|
| Requests / cues | 64 / 64 | 121 / 131 |
| English input ends a sentence | 26% | 100% |
| Burmese ends with ။ (complete sentence) | 42% | 100% |
| Literary register | 15% | 16% (style, not splitting) |
| Translate time | 4m13s | 3m58s → ~39 min per 1-hour video |

- The fragments are gone: "The plant is called" | "Camellia sinensis." gave အပင်ကို ခေါ်သည်မှာ | ကမဲလီယာ ဆီနင်စစ်။; now one
  sentence gives အပင်ကို ကမဲလီယာ ဆီနင်စစ်ဟု ခေါ်သည်။ "comment on the" | "last video." no longer leaves a
  stray ပေါ်တွင်. Merged short sentences also help: "about 30 years. And I am still learning." is now
  the farmer speaking (ကျွန်မ).
- When one sentence spans two cues, Burmese order puts some content in the other cue ("I read every single
  one of them," shows the "camera was out of focus" part). The sentence reads correctly; Claude could do
  better by splitting its own translation per cue (possible later change).
- Real video (whatiscuda, 1:30): 255 words → 27 sentences → 27 cues. Whisper had already cut that clip at
  sentence ends, so little changed there.
- Burmese cues have about as many visible glyphs as the English (0.9–1.1×; 1.3–1.5× code points because of
  stacked marks), so the 84-character limit holds and F13 must wrap Burmese to two lines.
- The 7B once wrote Thai script (ဖังก์ชัน for "function"). Fixed: the offline client retries a sentence whose
  translation has letters that are not Burmese, Latin or in the English source (up to 3 attempts; the last
  answer is kept if all fail). Claude is unchanged; per-cue splitting by Claude was tried and dropped
  (user decision 2026-12-17).

## M1 — Desktop MVP (F1–F7)

- [x] Go 1.26 (`toolchain go1.26.12` in go.mod), `wails3` v3.1.0 installed
- [x] Wails v3 app in `app/`, embedded page, drag & drop anywhere on the window + "Choose a video"
  (mp4, mkv, mov, webm, avi) (F1); progress per step, overall bar, elapsed + time left, Stop (F6)
- [x] Setup panel when files are missing: download with resume and SHA-256 check, or import a file you
  already have (matched by size, SHA-256 checked while copying) (F7)
- [x] Tool lookup (`engine.FindTool`): packaged `Contents/Helpers` / `bin\`, then PATH, then Homebrew and
  Claude Code's install folders. At app start the login shell's PATH is read (macOS), so an npm-installed
  `claude` finds `node` even when the app is opened from Finder
- [x] Spoken / written switch for the offline engine (default spoken); hidden when online
- [x] Offline / online switch; Claude Code sign-in check (`claude auth status`, sends nothing to Claude);
  states what is sent when online. Online-only setup asks only for the two speech models
- [x] Choices remembered in `settings.json`; the offline model stays loaded between videos and stops on quit
- [ ] Finer progress for Claude batches (`--output-format stream-json`): changes how the Claude engine is
  called, so left for the user to decide (Claude engine is unchanged unless asked)
- Exit: video → SRT without a terminal. **Mac: done.** Windows: Go code builds for Windows; the app still
  has to be built and tried on a Windows machine (`wails3 task build` there)

Build and run (from `app/`): `wails3 task package` → `bin/ThawBurmeseSub.app`; `wails3 dev` for live
reload. Tests: `go test ./...` at the repo root (the app's page must be built once first, by either task).

Checked on the Mac (2026-12-17):
- Same SRT files from the CLI before and after moving it onto `internal/engine` (byte-identical)
- With a Finder-like PATH (`/usr/bin:/bin:/usr/sbin:/sbin`) ffmpeg, whisper-cli, llama-server and claude are
  found; after reading the login PATH, `claude` is the terminal's one and `node` is found
- Through the real app code (Wails server mode in a browser): Status, StartJob and the finished event work;
  the finished screen shows a real subtitle line. Stop during speech recognition ended the job in 0.25 s,
  whisper-cli exited, and the finished audio step was kept; quitting the app stopped llama-server
- Every screen (setup, downloading, ready, running, finished, failed, stopped, Claude signed out) checked in
  light and dark mode

## M2 — Packaging + P1 (F8–F13)  ← current

### Part 1 — Packaging (bundled programs, DMG, installer, release workflow)

Decided 2026-12-17:
- ffmpeg is a small LGPL build that only reads audio (no libass yet): subtitles burned into the picture (F10)
  will need libass + HarfBuzz + Noto Sans Myanmar, so that build comes with F10
- macOS 13.3 or newer (llama.cpp's release build needs it), Apple silicon only
- Windows x64: Vulkan for the graphics card, CPU otherwise (picked at run time); the Microsoft C++ runtime
  DLLs ship next to the programs, so nothing else has to be installed
- No Apple or Microsoft signing (personal use): the release notes explain "Open Anyway" / "Run anyway"

Done:
- [x] Pinned versions with SHA-256 in `scripts/sidecars/versions.sh`: ffmpeg 9.1 (from source),
  whisper.cpp 1.9.6 (from source), llama.cpp b12977 (its release builds)
- [x] `scripts/sidecars/build-darwin.sh` → `dist/sidecars/darwin-arm64`; `build-ffmpeg.sh windows-amd64`
  (Linux + mingw-w64); `build-windows.ps1` → `dist/sidecars/windows-amd64` (written, first run is in CI)
- [x] `scripts/sidecars/smoke-test.sh DIR`: runs the bundled programs through the app's own code
  (`internal/engine` TestBundledTools) with tiny test models
- [x] The app looks in `Contents/Helpers` (Mac) or `bin\` next to the exe (Windows), including their
  `whisper/` and `llama/` subfolders, before PATH
- [x] Mac packaging copies the programs into `Contents/Helpers` and signs each one (ad hoc);
  `REQUIRE_SIDECARS=true` stops the build if they are missing
- [x] Windows installer (`project.nsi`) installs them to `bin\`, replacing the previous version's;
  `ARG_REQUIRE_SIDECARS` stops the build if they are missing
- [x] `scripts/set-version.sh vX.Y.Z` stamps a tag's version into the build files (CI only)
- [x] `.github/workflows/release.yml`: on a `v*` tag, builds and smoke-tests the programs on GitHub's Mac and
  Windows machines, builds the DMG and installer, runs the Go tests, publishes a release with
  `.github/release-notes.md` and SHA256SUMS.txt. "Run workflow" builds without releasing

To do:
- [ ] First workflow run (needs a push); fix whatever the first Windows build turns up
- [ ] Exit: on a clean machine, installer only, one video processed successfully. Mac: the packaged app
  processed a 6½-minute video with only its own programs (see below); still to try on a second Mac and a
  Windows PC with the release files

Build locally (Mac): `scripts/sidecars/build-darwin.sh`, then from `app/`:
`wails3 task darwin:package:dmg REQUIRE_SIDECARS=true` → `bin/ThawBurmeseSub.dmg`.

Checked on the Mac (2026-12-17):
- The bundled programs need nothing outside macOS (llama-server uses its own bundled libraries), minimum 13.3
- ffmpeg read 20 test videos (mp4, mov, mkv, webm, avi; AAC, AC-3, E-AC-3, DTS, Opus, Vorbis, MP3, MP2,
  FLAC, ALAC, WMA, PCM) and wrote the exact WAV the app asks for
- Smoke test passed; the DMG (22 MB, app 53 MB) passes `codesign --verify --deep --strict`
- The packaged app turned a 6½-minute video into 131 Burmese subtitles offline in about 5 minutes, with
  ffmpeg, whisper-cli and llama-server all running from `Contents/Helpers`
- Windows ffmpeg cross-build: one 2.8 MB `ffmpeg.exe` that needs only DLLs that ship with Windows
- The installer script (NSIS 3.09) puts the programs under `bin\` with their folders; a release build
  without them stops with a clear error

### Part 2 — P1 features

- Queue + history (F8), preview with SRT→WebVTT (F9), burn-in (F10), bilingual SRT (F11), settings (F12), Burmese line wrap (F13)

## M3 — Quality (F14, F15)

- In-app Burmese line editing before export (F14)
- ~~Sentence regrouping from word timestamps before translation (F15)~~ done early, see F15 above

### Subtitle timing and speech model choice (2026-12-17, from user reports on movies)

- [x] Subtitles no longer stay on after the speaker stops or appear before they start. Cause:
  with voice detection, whisper-cli 1.9.6 joins the speech with 0.1 s of silence between
  spans and maps word times back by stretching each 0.1 s over the whole silence it replaced,
  so a word ending a little into it ends seconds into the real pause. `asr.SnapToSpeech` reads
  the detected spans from whisper-cli's log (`vad_segment_info`) and keeps every word inside
  the span it overlaps most. Test: 40 s of speech with two 8 s silences put in; before, one
  line stayed 7 s too long and another appeared 5.4 s early; after, all four edges match the
  speech. Word caches are version 3, so older jobs are transcribed again once
- [x] Choice of speech recognition model, per video: Fast (large-v3-turbo q5_0, 575 MB, the
  default) or Accurate (large-v3 q5_0, 1.1 GB, slower; fewer mistakes with music, noise and
  accents). App: a "Speech recognition" switch, remembered; the setup panel downloads only
  the chosen model. CLI: `--asr` on `run` and `models pull`. Each model keeps its own word
  cache (`words-<model>.json`), so both can be tried on the same video
- [x] large-v3 sometimes wrote a whole video in lowercase without punctuation, so sentences
  could only be cut at pauses (5 sentences instead of 12 on the test clip). It now gets a
  short punctuated example before every 30-second window (`asr` prompt in models.json,
  `--prompt --carry-initial-prompt`, about 8% slower); Fast punctuates best without one

### Three film problems (2026-12-17, from a user's one-hour AI film, Accurate + Claude)

- [x] Stray sentence starts: Whisper timed the first words of a sentence before a pause
  ("…calling murder mercy. Fear" [2 s] "makes children cruel."), so they ended the previous
  subtitle and were translated with it (95 times in the first 28 minutes). `subtitle.pullForward`
  moves up to 6 words that follow a sentence end, sit before a pause and are continued in
  lowercase after it, to where the speech resumes. Needs no new transcription
- [x] A line repeated for half the film: Whisper made up "Missing due to witch-slaying" from its
  own carried-over text at 28:09 and repeated it 987 times to the end; alone, that half is
  normal dialogue. Whisper now keeps no earlier text between 30-second windows: `--max-context`
  0, or 25 for large-v3 (its 24-token prompt + 1; 0 would drop the prompt too). Whole film
  after: 0 repeats
- [x] Dialogue under loud music missed: Silero found 2 of 13 lines in 1:09-2:16 (still few at a
  threshold of 0.1); Whisper without voice detection hears them all. Turning voice detection
  off is not the answer (Whisper's own times then spread a sentence over an 8 s silence). So
  when it left out stretches of at least 2 s that are louder than -40 dBFS, Whisper hears the
  whole file again without it (same prompt and context) and the words in those stretches are
  added (`asr` gaps.go). Words at a stretch's edges that repeat the main pass's neighbours are
  dropped (a sentence running into the next speech is timed seconds early without voice
  detection). Quiet pauses need no second pass, so a talk pays nothing; the film paid about
  5 minutes per hour with large-v3. Tried first and dropped: cutting the stretches out and
  joining them with silence made Whisper repeat its prompt over the silence and invent
  looping lines ("I can't do this to you!" x9). Film result: dialogue at 1:09-2:16 back, no
  invented lines, cues ending in a stray word 175 -> 0
- Word caches are version 5: older jobs are transcribed again once

### Offline name list (2026-12-19)

- [x] Offline translation now keeps names in English too, as online does. Qwen3.5-4B (Q4_K_M,
  2.7 GB, Apache 2.0; a required download for offline, role `names` in models.json) reads the
  whole transcript once and lists people and places with their misheard forms
  (`translate.LocalNames`; no thinking, presence penalty 1.5, list lengths capped in the JSON
  schema, which stopped it looping). Its answer is checked against the transcript: titles are
  dropped ("Queen Lissandra" → Lissandra), names made only of words the transcript also uses
  in lower case are dropped ("Queen", "Deep Prince", "the Temple"), and so are spellings the
  transcript does not have ("Tamaia"). Hy-MT3 then gets its terminology hint before each
  sentence with a name (`参考下面的翻译：` / `Tharia 翻译成 Thalia`), and a line ending in a
  name gets ။ instead of the English full stop
- [x] One model at a time: Qwen loads for the list, then Hy-MT3 takes its place; both start
  only when needed, so a video whose sentences are all saved starts neither
- [x] Tested first on 44 film lines × 2 runs: names kept in English 0/36 → 36/36, misheard names
  written right; 153 s against 136 s (most of those lines have a name). Tried and not taken: telling Hy-MT3 the speaker's
  gender (Qwen and Gemma 4 E4B guessed who speaks no better than chance) and giving it the
  lines around each sentence (twice as slow, more mistakes)
- [x] App: a chosen or dropped video now waits for **Generate subtitles**, so the settings can
  be changed first; dropping another video replaces it
- [x] Speed, one-hour film on an M3 Pro: speech recognition (Accurate) 8.5 min; offline
  translation 21.5 min (name list 1 min 8 s of it), against 3.5 min online. Hy-MT3 writes
  about 82 tokens per Burmese sentence, so writing, not reading, takes the time (the shared
  prompt is reused; the name hints cost about 8 s). Offline now translates 8 sentences at once
  instead of 4, in the same memory: 100 film sentences in 92-95 s instead of 134-138 s (90-93
  against 62-63 tokens/s in total), no retries, same length and doubled-ending rate; the film's
  translation goes from about 21.5 to about 15 min

## M4 — More video languages: Chinese and Japanese, then Korean  ← started 2026-12-20

Decided 2026-12-17 (planned ahead of M2 Part 2 at the user's request): Burmese stays the subtitle
language; the video can be English, Korean, Japanese or Chinese. The user chooses the video's
language (English by default). Output: `<name>.my.srt` plus `<name>.<lang>.srt` (en, ko, ja, zh).

What already works for every language: speech detection (Silero VAD), the timing fix
(`asr.SnapToSpeech`), Whisper large-v3 and large-v3-turbo (both multilingual), Hy-MT3 offline
translation (its model card lists Chinese, Japanese, Korean and Burmese among its 33 main
languages; its prompt does not name the source language), and Claude.

Checked with whisper-cli 1.9.6 on short macOS text-to-speech clips (2026-12-17):
- Korean behaves like English: one-word mode (`-ml 1 -sow`) gives one timed word per space-separated
  word, with `.` and `?` at sentence ends
- Japanese and Chinese have no spaces, so one-word mode returns the whole clip as one to three
  "words" (no timing to lay out subtitles). Without `-sow`, `-ml 1` gives one timed piece per
  Whisper token: 54 pieces for 17 s of Japanese. Some pieces are part of a word (お|茶, 育|て|ら|れ)
- Chinese came out as one run joined by commas with a single `。` at the very end, so sentences
  have to be found mostly from pauses

Decided 2026-12-20 with the user: Chinese and Japanese first, together (both are written without
spaces, so the same work covers both), then Korean. Chinese means Mandarin in Simplified
characters. In the Burmese, Chinese and Japanese names are written by their sound in Burmese
letters (English videos keep names in English, as now). Claude's instructions may change to name
the video's language; English videos must give the same files as before.

Checked again on 2026-12-20 with whisper-cli 1.9.6, large-v3-turbo, `-ml 1` without `-sow`, on
macOS text-to-speech dialogues (Tingting, Kyoko) with pauses:
- Chinese: one timed piece per token (`李|明|,|你|今天|怎么…`), good times, sentence punctuation
  kept on clear speech; Whisper writes some of it in ASCII (`,` `?`)
- Japanese: a character can be split over two pieces (`ン�` + `�ニ` for ビ in コンビニ): the JSON
  has the two halves as raw bytes, which Go's JSON reader turns into U+FFFD, so the raw bytes
  have to be read and joined. Pieces do not follow words (`ま|です|ぐ` for まで + すぐ)

### Part 1 — Chinese and Japanese

- [x] Video language setting end to end: `engine.Options.Lang` (en default, zh, ja), passed to
  whisper-cli (`-l`); app: a "Video language" choice, remembered; CLI: `--lang`; job log
- [x] Files and caches: the second SRT is `<name>.<lang>.srt` (`.en.srt` as before); the words
  cache per speech model and language
- [x] Speech recognition in timed pieces: `-ml 1` without `-sow`; the raw bytes of each piece
  read and a character split over two pieces joined; a punctuation piece attached to the one
  before it; Latin letters split over pieces joined into one word; ASCII `, ? ! .` pieces written
  as `，？！。` (Japanese comma `、`)
- [x] Reworked after the first real video (engine v0.2.1, 2026-12-20). `-ml 1` gave no punctuation
  and bad times on real speech (a word's first character stretched over the pause before it), so
  sentences were cut inside words and some subtitles came seconds early. Now:
  - an example prompt per language, with just enough context to hold it (prompt tokens + 1):
    `以下是普通话的句子。` (10 tokens) and `こんにちは。お元気ですか？はい、元気です。` (15)
  - Whisper's own segments with their tokens (`-ojf`); each token timed by DTW (`-dtw`, a preset
    per speech model in models.json; it needs `-nfa`), turned into video time through the
    `vad_start`/`vad_end` of each speech span in whisper-cli's log; a token ends where the next
    one starts, or where its speech span ends if that comes first
  - ASCII punctuation is widened only after a Chinese or Japanese character (the English said in a
    Chinese video keeps `,` `.`), and English endings join their word (`we'll`)
  - Cost: speech recognition about 15% slower (flash attention off for DTW)
- [x] Sentences and subtitles: pieces joined without spaces; sentence ends at `。？！`; Chinese
  mostly at pauses; good cut points are punctuation and pauses, never inside a word if avoidable;
  about 2 lines of 16 characters (Chinese) and 13 (Japanese), to be tuned on the real clips
- [x] Online (Claude): instructions name the video's language; names written by sound in
  Burmese letters, one spelling per name in the name list; the check for non-Burmese words
  treats Chinese and Japanese characters as foreign. English keeps its prompts word for word;
  Chinese and Japanese have their own prompt files, and the spelling check also covers
  characters' names (it fixed ဆာကူရ → ဆာကူရာ for 桜 on the test clip)
- [x] Offline: Hy-MT3 needs no prompt change (its prompt does not name the source language), and
  writes names by their sound in Burmese letters itself (李明 → လီမင်, 桜 → ဆာကူရာ on the test
  clips). Chinese and Japanese videos run without the name list for now: its prompt and checks
  read English words
- [ ] Offline name list for Chinese and Japanese, once the real clips show whether names drift: the
  name list finds the names in the transcript, Hy-MT3 gives each one Burmese spelling, and its
  terminology hint (`X 翻译成 Y`) keeps that spelling in every line
- [x] Simplified Chinese: without a prompt, 10 of 610 subtitles of the real video had Traditional
  characters (這部電影, 討厭); with the Simplified example prompt, none of 679
- [ ] Tests: unit tests (pieces, split characters, grouping, file names) and the text-to-speech
  clips end to end, offline and online, are done (2026-12-20). A real Chinese video (45 min, a
  Chinese lesson with an English narrator and a dubbed cartoon), Fast, offline and online
  (2026-12-20): subtitles that stop on a Chinese character without punctuation 151 → 18 (most
  now at a real pause), and subtitles that started seconds early now start with the voice.
  Still to do: a real Japanese clip from the user; Accurate on a real clip
- [ ] Known limits from the real Chinese video: a slowly spoken sentence longer than a subtitle's
  7 s, with no comma in it, can still be cut inside a word (我要你明天一 | 早就…): the app does not
  know Chinese word boundaries. Offline, names that are also words are translated as words
  (谢老板, Mr. Krabs, became "thank you, boss"): the offline name list item above
- Exit: a Chinese and a Japanese video give `name.zh.srt` / `name.ja.srt` with good timing and
  readable lines, and `name.my.srt` the user is happy with, offline and online; English videos
  give the same files as before

### Part 2 — Korean

- [ ] Korean in the video language setting (Part 1 builds the setting, files and caches)
- [ ] Accurate's example prompt per language: the English one only for English videos (it would
  pull Whisper towards English); a Korean one only if large-v3 drops punctuation on real clips
- [ ] Sentences and subtitles for Korean: sentence ends at `. ? !` already work; the English word
  lists (abbreviations, "and", "but", …) are skipped; good cut points are commas, pauses and Korean
  connective endings (-고, -지만, -는데, -면, -서, -니까); a shorter line limit than English's 84
  characters, tuned on real clips
- [ ] Translation: offline needs no change (to be confirmed on real clips). Online: Claude's
  instructions name the video's language instead of "English". This changes the Claude engine,
  so it is done only with the user's OK
- [ ] Tests: unit tests (Korean sentence grouping, file names, `-l ko`), a text-to-speech clip end
  to end, and a real 5–10 minute Korean clip from the user; Fast and Accurate compared on it
- Exit: a Korean video gives `name.ko.srt` and `name.my.srt` with good timing and readable Korean
  lines, the user is happy with the Burmese, and English videos give the same files as before

Later, if wanted: "Detect automatically" (`-l auto`; whisper-cli reports the language it found).

Needs from the user: a 5–10 minute clip per language with clear dialogue (drama, anime,
variety show), and judging the Burmese translation.

## M5 — Shared engine  ← started 2026-12-20

The engine is now its own private repository, `github.com/ThawThuHan/thawburmesesub-engine`; this
milestone's plan and checklist are kept there, in `docs/PLAN.md`.

## M6 — Voice-over  ← started 2026-12-28

A second tab in the app reads a Burmese SRT aloud with Google's text-to-speech and the user's own
API key. Decided with the user: WAV audio only (no mixing into the video, no MP3), three voices
with Charon as the default, and a key the user can change at any time.

- [x] Engine `voice/`: subtitles of one sentence joined; about 10 sentences per request (the key
  tested allows 10 requests a minute) and the recording cut at its pauses, chosen by length and by
  how long each sentence should take; half as many sentences again when a cut looks wrong; long
  sentences spoken rapidly, then up to 1.35 times as fast (WSOLA in Go: the bundled ffmpeg has no
  tempo filter); each finished sentence cached
- [x] App: Voice-over tab, key in Keychain / Credential Manager (go-keyring), "Make a voice-over"
  after subtitles
- [x] Checked with Google (2026-12-28): 121 sentences, 7:22 long, in 2:23; 20 sampled sentences
  written down again by Gemini all matched their own subtitle
- [ ] The user listens to a real film's voice-over
- [ ] Tried on Windows
- [x] Engine tagged v0.3.0, `go.mod` switched from the local folder to that tag

## Facts checked against sources (2026-12-16)

| Item | PRD | Checked |
|---|---|---|
| Hy-MT3-7B GGUF Q4_K_M | ~4.5 GB | 5,145,531,232 bytes (tencent/Hy-MT3-7B-GGUF) |
| Hy-MT3-1.8B GGUF Q4_K_M | ~1.2 GB | 1,348,432,160 bytes (tencent/Hy-MT3-1.8B-GGUF); dropped |
| Qwen3.5-4B GGUF Q4_K_M (added 2026-12-19) | — | 2,740,937,888 bytes (unsloth/Qwen3.5-4B-GGUF), SHA-256 matches Hugging Face's |
| Silero VAD v6.2.0 | ~1 MB | 885,098 bytes (ggml-org/whisper-vad) |
| Whisper large-v3-turbo-q5_0 | 547 MiB | 574,041,195 bytes ✓ |
| Prompt | "Translate the following segment into Burmese, without additional explanation." | README "Default Translation" (English): `Translate the following text into Burmese. Note that you should only output the translated result without any additional explanation:\n\n{source_text}` |
| llama.cpp | upstream, no fork | ✓; README runs it with `--jinja` |
