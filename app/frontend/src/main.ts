import "./style.css";
import { Events } from "@wailsio/runtime";
import { Service } from "../bindings/thaw-burmese-subtitle/app/index.js";
import type {
  ClaudeInfo, JobDone, JobFailed, JobProgress, LanguageInfo, ModelInfo, Settings, Status, ToolInfo, Transfer, UpdateInfo,
} from "../bindings/thaw-burmese-subtitle/app/index.js";
import { initVoice, renderVoicePanel, renderVoiceScreen, voice, voiceAct, voiceDrop } from "./voice.js";
import * as Ev from "../bindings/events/index.js";

// "chosen": a video is picked and waits for Generate, so the settings can still be changed.
type View = "home" | "chosen" | "running" | "done" | "failed";

const state = {
  tab: "subs" as "subs" | "voice",
  status: null as Status | null,
  settings: { engine: "local", lang: "en", asr: "", style: "spoken", voice: "" } as Settings,
  claude: null as ClaudeInfo | null,
  claudeChecking: false,
  update: null as UpdateInfo | null, // null until the first update check answers
  updateChecking: false,
  view: "home" as View,
  video: "",
  progress: null as JobProgress | null,
  jobNote: "",
  done: null as JobDone | null,
  failed: null as JobFailed | null,
  transferring: false,
  transfer: null as Transfer | null,
  notice: { text: "", bad: false },
};

// The video languages' names in Burmese, and their tags for the page, which pick the right
// Chinese or Japanese letter shapes.
const LANG_MY: Record<string, string> = { en: "အင်္ဂလိပ်", zh: "တရုတ်", ja: "ဂျပန်" };
const LANG_TAG: Record<string, string> = { en: "en", zh: "zh-Hans", ja: "ja" };

// The chosen video language.
function language(): LanguageInfo {
  return state.status?.languages?.find((l) => l.code === state.settings.lang)
    ?? { code: "en", name: "English", short: "English" };
}

// The four steps of a job, in order. Burmese lines are shown as the screen's subtitle.
function steps() {
  const l = language();
  return [
    { en: "Getting the audio", my: "အသံကို ထုတ်ယူနေပါတယ်", label: "Get the audio" },
    { en: `Listening to the ${l.short} speech`, my: `${LANG_MY[l.code] ?? ""}စကားကို နားထောင်နေပါတယ်`, label: `Write down the ${l.short} speech` },
    { en: "Translating into Burmese", my: "မြန်မာလို ဘာသာပြန်နေပါတယ်", label: "Translate into Burmese" },
    { en: "Saving the subtitle files", my: "စာတန်းထိုးဖိုင်တွေ သိမ်းနေပါတယ်", label: "Save the subtitle files" },
  ];
}

// Homebrew package for each program, for the setup hint on macOS.
const BREW: Record<string, string> = { ffmpeg: "ffmpeg", "whisper-cli": "whisper-cpp", "llama-server": "llama.cpp" };

const isMac = navigator.userAgent.includes("Mac");
document.documentElement.classList.toggle("mac", isMac);

export const $ = (id: string) => document.getElementById(id)!;
export const esc = (s: string) =>
  s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);
export const basename = (p: string) => p.split(/[\\/]/).pop() ?? p;
export const errText = (e: unknown) => String((e as any)?.message ?? e).replace(/^Error:\s*/, "");

export function clock(sec: number): string {
  const s = Math.max(0, Math.round(sec));
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
  const mm = h > 0 ? String(m).padStart(2, "0") : String(m);
  return (h > 0 ? `${h}:` : "") + `${mm}:${String(r).padStart(2, "0")}`;
}

function size(bytes: number): string {
  return bytes >= 1e9 ? `${(bytes / 1e9).toFixed(1)} GB` : `${Math.max(1, Math.round(bytes / 1e6))} MB`;
}

// The models the current choices use: of the speech models, only the chosen one.
function neededModels(): ModelInfo[] {
  const eng = state.settings.engine;
  return (state.status?.models ?? []).filter(
    (m) => (eng === "local" || !m.offlineOnly) && (!m.speech || m.id === state.settings.asr));
}

// What the chosen engine still needs.
function missing(): { models: ModelInfo[]; tools: ToolInfo[] } {
  const st = state.status;
  if (!st) return { models: [], tools: [] };
  const eng = state.settings.engine;
  return {
    models: neededModels().filter((m) => !m.installed),
    // Claude Code's own state is reported by ClaudeStatus.
    tools: (st.tools ?? []).filter((t) => !t.path && t.name !== "claude" && (t.for === "both" || t.for === eng)),
  };
}

function ready(): boolean {
  if (!state.status) return false;
  const m = missing();
  if (m.models.length || m.tools.length) return false;
  return state.settings.engine === "local" || !!state.claude?.loggedIn;
}

const busy = () => state.view === "running" || state.transferring;

/* ---------- rendering ---------- */

function render() {
  renderBar();
  if (state.tab === "voice") renderVoiceScreen();
  else renderScreen();
  renderPanel();
  renderVersion();
}

// renderTab redraws after news about one tab, if that tab is the one shown.
function renderTab(tab: "subs" | "voice") {
  if (state.tab === tab) render();
}

function renderBar() {
  $("engine").hidden = state.tab === "voice"; // the choice is about translation only
  for (const b of $("tabs").querySelectorAll<HTMLButtonElement>("button")) {
    b.setAttribute("aria-selected", String(b.dataset.tab === state.tab));
  }
  for (const b of $("engine").querySelectorAll<HTMLButtonElement>("button")) {
    b.setAttribute("aria-checked", String(b.dataset.engine === state.settings.engine));
    b.disabled = busy();
  }
}

// setSubtitle shows a Burmese line over a line in English, or in the video's language (lang).
export function setSubtitle(my: string, en: string, lang = "en") {
  $("sub-my").textContent = my;
  $("sub-en").textContent = en;
  $("sub-en").lang = lang;
}

function renderScreen() {
  const screen = $("screen");
  const center = $("screen-center");
  const canDrop = state.view !== "running" && !state.transferring && ready();
  screen.classList.toggle("accepts", canDrop);
  screen.classList.toggle("failed", state.view === "failed" && !state.failed?.cancelled);
  const m = missing();
  const choosing = state.view === "home" || state.view === "chosen";
  screen.classList.toggle("compact", choosing && (m.models.length > 0 || m.tools.length > 0 || state.transferring));
  $("screen-file").textContent = state.view === "home" ? "" : basename(state.video);
  center.innerHTML = "";
  let fill = 0;

  switch (state.view) {
    case "home":
      if (!state.status) {
        setSubtitle("", "");
      } else if (canDrop) {
        center.innerHTML = `<button class="btn" data-act="choose">Choose a video</button>
          <p class="hint">mp4, mkv, mov, webm or avi</p>`;
        setSubtitle("ဗီဒီယိုကို ဒီမှာ ဆွဲထည့်ပါ", "Drop a video here");
      } else if (state.settings.engine === "claude" && !state.claude) {
        setSubtitle("", "Checking Claude Code…");
      } else {
        setSubtitle("ပြင်ဆင်မှု မပြီးသေးပါ", "Finish the setup below first");
      }
      break;
    case "chosen":
      if (ready()) {
        center.innerHTML = `<button class="btn primary" data-act="generate">Generate subtitles</button>
          <button class="link" data-act="choose">Choose another video</button>`;
        setSubtitle("စာတန်းထိုး ထုတ်ဖို့ အသင့်ဖြစ်ပါပြီ", "Ready to make subtitles");
      } else if (state.settings.engine === "claude" && !state.claude) {
        setSubtitle("", "Checking Claude Code…");
      } else {
        setSubtitle("ပြင်ဆင်မှု မပြီးသေးပါ", "Finish the setup below first");
      }
      break;
    case "running": {
      const p = state.progress;
      const step = steps()[p?.stage ?? 0];
      setSubtitle(step.my, step.en);
      fill = p?.overall ?? 0;
      break;
    }
    case "done": {
      const d = state.done!;
      if (d.sampleMy) setSubtitle(d.sampleMy, d.sampleSrc, LANG_TAG[state.settings.lang] ?? "en");
      else setSubtitle("စာတန်းထိုး အသင့်ဖြစ်ပါပြီ", "Subtitles are ready");
      fill = 1;
      break;
    }
    case "failed":
      if (state.failed?.cancelled) setSubtitle("ရပ်လိုက်ပါပြီ", "Stopped");
      else setSubtitle("အဆင်မပြေ ဖြစ်သွားပါတယ်", "Couldn't finish");
      fill = state.progress?.overall ?? 0;
      break;
  }
  $("scrub-fill").style.width = `${(fill * 100).toFixed(1)}%`;
}

function renderPanel() {
  if (state.tab === "voice") {
    renderVoicePanel();
    return;
  }
  const html = {
    home: homePanel,
    chosen: homePanel,
    running: runningPanel,
    done: donePanel,
    failed: failedPanel,
  }[state.view]();
  $("panel").innerHTML = html;
}

// The app's version, and whether a newer one is out.
function renderVersion() {
  const u = state.update;
  let html = "";
  if (u?.current === "dev") html = "Development build";
  else if (u && state.updateChecking) html = `Version ${esc(u.current)}. Checking for a newer version…`;
  else if (u?.newer)
    html = `Version ${esc(u.latest)} is out (you have ${esc(u.current)}). <button class="link" data-act="release">Download</button>`;
  else if (u) {
    const newest = u.latest ? " This is the newest version." : "";
    html = `Version ${esc(u.current)}.${newest} <button class="link" data-act="update">Check again</button>`;
  }
  $("version").innerHTML = html;
}

function noticeHTML(): string {
  const n = state.notice;
  return n.text ? `<p class="${n.bad ? "bad" : ""}">${esc(n.text)}</p>` : "";
}

function homePanel(): string {
  if (!state.status) return `<p class="muted">Loading…</p>`;
  const s = state.settings;
  let out = noticeHTML() + setupHTML() + languageHTML() + speechHTML();

  if (s.engine === "local") {
    out += `<div class="row">
        <span>Burmese style</span>
        <div class="seg" role="radiogroup" aria-label="Burmese style">
          <button type="button" role="radio" data-act="style" data-style="spoken" aria-checked="${s.style === "spoken"}">Spoken</button>
          <button type="button" role="radio" data-act="style" data-style="written" aria-checked="${s.style === "written"}">Written</button>
        </div>
      </div>
      <p class="muted small">${s.style === "spoken"
        ? `Everyday spoken Burmese, as in film subtitles: <span class="my" lang="my">တယ်၊ ဘူး၊ ပါတယ်</span>.`
        : `Formal written Burmese, as in the news: <span class="my" lang="my">သည်၊ ၏၊ ပါသည်</span>.`}</p>`;
  } else {
    const c = state.claude;
    let line: string;
    if (state.claudeChecking || !c) line = `<span class="dot"></span><span>Checking Claude Code…</span>`;
    else if (c.loggedIn) line = `<span class="dot ok"></span><span>Claude Code is signed in${c.plan ? ` (${esc(c.plan)} plan)` : ""}.</span>`;
    else line = `<span class="dot bad"></span><span>${esc(c.problem)} <button class="link" data-act="claude">Check again</button></span>`;
    out += `<div class="status-line">${line}</div>${state.claudeChecking ? "" : claudeDetails(c)}
      <p class="muted small">Only the ${esc(language().short)} text is sent to Anthropic; the video and audio stay on this computer.
      Translations count toward your Claude plan. Claude always writes spoken Burmese.</p>`;
  }

  out += `<p class="muted small">Subtitles are saved next to the video, as <i>name</i>.my.srt and <i>name</i>.${esc(language().code)}.srt.</p>`;
  return out;
}

// The choice of the video's language. Names are kept in English letters only for English.
function languageHTML(): string {
  const langs = state.status?.languages ?? [];
  if (langs.length < 2) return "";
  const cur = language();
  let note = "Names of people and places stay in English letters.";
  if (cur.code !== "en") {
    note = "Names of people and places are written by their sound in Burmese letters.";
    if (cur.name !== cur.short) note = esc(cur.name) + ". " + note; // "Chinese (Mandarin)."
  }
  const buttons = langs.map((l) =>
    `<button type="button" role="radio" data-act="lang" data-lang="${esc(l.code)}" aria-checked="${l.code === cur.code}">${esc(l.short)}</button>`);
  return `<div class="row">
      <span>Video language</span>
      <div class="seg" role="radiogroup" aria-label="Video language">${buttons.join("")}</div>
    </div>
    <p class="muted small">${note}</p>`;
}

// What the Claude check found: which claude program the app runs (it can differ from the
// one in Terminal or in an editor), its version and its account. Nothing when none was found.
function claudeDetails(c: ClaudeInfo | null): string {
  if (!c?.path) return "";
  const rows: [string, string][] = [
    ["Program", `<code>${esc(c.path)}</code>`],
    ["Version", c.version ? esc(c.version) : "Didn't say"],
    ...claudeAccountRows(c),
  ];
  return `<dl class="facts small">${rows.map(([k, v]) => "<dt>" + k + "</dt><dd>" + v + "</dd>").join("")}</dl>`;
}

// The account rows of claudeDetails, already escaped.
function claudeAccountRows(c: ClaudeInfo): [string, string][] {
  if (!c.checked) return [["Account", "Couldn't check"]];
  if (!c.loggedIn) return [["Account", "Not signed in"]];
  let account = "Didn't say";
  if (c.account) account = c.org ? `${esc(c.account)} (${esc(c.org)})` : esc(c.account);
  const rows: [string, string][] = [["Account", account]];
  const how = [c.method, c.plan ? c.plan + " plan" : ""].filter(Boolean).join(", ");
  if (how) rows.push(["Signed in with", esc(how)]);
  const ends = new Date(c.expiresAt);
  if (c.expiresAt && !Number.isNaN(ends.getTime()))
    rows.push(["Login ends", esc(ends.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" }))]);
  return rows;
}

// The choice of speech recognition model, for both engines.
function speechHTML(): string {
  const choices = (state.status?.models ?? []).filter((m) => m.speech);
  if (choices.length < 2) return "";
  const cur = choices.find((m) => m.id === state.settings.asr) ?? choices[0];
  const off = state.transferring ? " disabled" : "";
  return `<div class="row">
      <span>Speech recognition</span>
      <div class="seg" role="radiogroup" aria-label="Speech recognition">
        ${choices.map((m) => `<button type="button" role="radio" data-act="asr" data-asr="${esc(m.id)}" aria-checked="${m.id === cur.id}"${off}>${esc(m.choice)}</button>`).join("")}
      </div>
    </div>
    <p class="muted small">${esc(cur.note)}${cur.installed ? "" : ` Needs a ${size(cur.size)} download first.`}</p>`;
}

function setupHTML(): string {
  const m = missing();
  if (!m.models.length && !m.tools.length && !state.transferring) return "";
  const eng = state.settings.engine;
  const needed = neededModels();
  const t = state.transfer;

  let out = `<h2>Setup</h2>
    <p class="muted">${eng === "local"
      ? "These files are needed once. After that, everything runs on this computer."
      : `Listening to the ${esc(language().short)} speech needs these files once.`}</p>
    <ul class="list">`;
  for (const x of needed) {
    const active = state.transferring && t?.id === x.id;
    const mark = x.installed ? "✓" : active ? "↓" : "";
    const meta = active ? `${size(t!.done)} of ${size(t!.total)}` : x.installed ? "Ready" : size(x.size);
    const label = x.speech ? `${esc(x.label)} <span class="muted small">${esc(x.choice)}</span>` : esc(x.label);
    out += `<li><span class="mark">${mark}</span><span>${label}</span><span class="meta">${meta}</span>`;
    if (active) out += `<div class="bar-track"><div class="bar-fill" style="width:${((t!.done / t!.total) * 100).toFixed(1)}%"></div></div>`;
    out += `</li>`;
  }
  out += `</ul>`;

  if (m.models.length || state.transferring) {
    const total = m.models.reduce((n, x) => n + x.size, 0);
    out += state.transferring
      ? `<div class="actions"><button class="btn" data-act="cancel">Stop</button>
          <span class="muted small">An unfinished download continues from where it stopped next time.</span></div>`
      : `<div class="actions">
          <button class="btn primary" data-act="download">Download ${size(total)}</button>
          <button class="link" data-act="import">Import a file you already have…</button></div>`;
  }
  if (m.tools.length) {
    const names = m.tools.map((x) => x.name).join(", ");
    out += `<p class="bad">Not found on this computer: ${esc(names)}.</p>
      <p class="muted small">${isMac
        ? `Install with Homebrew: <code>brew install ${m.tools.map((x) => BREW[x.name] ?? x.name).join(" ")}</code>`
        : "Put ffmpeg.exe, whisper-cli.exe and llama-server.exe in the bin folder next to the app."}
      <button class="link" data-act="refresh">Check again</button></p>`;
  }
  return out;
}

function runningPanel(): string {
  const p = state.progress;
  let out = `<ol class="list steps">`;
  steps().forEach((s, i) => {
    const cur = p?.stage ?? -1;
    const cls = i < cur ? "done" : i === cur ? "active" : "waiting";
    const mark = i < cur ? "✓" : String(i + 1);
    let meta = "";
    if (i === cur && p) meta = [p.detail, `${Math.floor(p.stageFraction * 100)}%`].filter(Boolean).join("  ");
    out += `<li class="${cls}"><span class="mark">${mark}</span><span>${s.label}</span><span class="meta">${esc(meta)}</span></li>`;
  });
  out += `</ol>`;
  if (p) {
    out += `<p class="muted">${clock(p.elapsed)} elapsed${p.eta > 0 ? `, about ${clock(p.eta)} left` : ""}</p>`;
  }
  if (state.jobNote) out += `<p class="muted small">${esc(state.jobNote)}</p>`;
  out += `<div class="actions"><button class="btn" data-act="cancel">Stop</button></div>`;
  return out;
}

function donePanel(): string {
  const d = state.done!;
  const file = (path: string, what: string) =>
    `<li><span><span class="name">${esc(basename(path))}</span> <span class="muted small">${what}</span></span>
       <button class="btn" data-act="reveal" data-path="${esc(path)}">Show in folder</button></li>`;
  return `<h2>Subtitles are ready</h2>
    <ul class="list files">${file(d.burmeseSrt, "Burmese")}${file(d.sourceSrt, esc(language().short))}</ul>
    <p class="muted">${d.sentences} sentences, ${d.cues} subtitles. Took ${clock(d.elapsed)} for a ${clock(d.media)} video.</p>
    <div class="actions"><button class="btn primary" data-act="home">Make subtitles for another video</button>
      <button class="btn" data-act="voice-from" data-path="${esc(d.burmeseSrt)}">Make a voice-over</button></div>`;
}

function failedPanel(): string {
  const f = state.failed!;
  let out = f.cancelled
    ? `<p>Stopped. The finished steps are saved, so starting this video again picks up where it stopped.</p>`
    : `<p class="bad">Couldn't finish this video.</p><p class="muted small">${esc(f.message)}</p>`;
  out += `<div class="actions"><button class="btn primary" data-act="again">Start again</button>`;
  if (f.logPath) out += `<button class="btn" data-act="reveal" data-path="${esc(f.logPath)}">Show log</button>`;
  out += `<button class="link" data-act="home">Choose another video</button></div>`;
  return out;
}

/* ---------- actions ---------- */

async function refresh() {
  const first = !state.status;
  state.status = await Service.Status();
  if (first) state.settings = state.status.settings;
  render();
}

async function checkClaude() {
  state.claudeChecking = true;
  render();
  try {
    state.claude = await Service.ClaudeStatus();
  } finally {
    state.claudeChecking = false;
    render();
  }
}

// checkUpdate asks whether a newer version of the app is out: once when the app opens, and
// again from "Check again".
async function checkUpdate() {
  state.updateChecking = true;
  renderVersion();
  try {
    state.update = await Service.CheckUpdate();
  } finally {
    state.updateChecking = false;
    renderVersion();
  }
}

// pick holds a video until Generate is clicked.
function pick(video: string) {
  state.notice = { text: "", bad: false };
  state.video = video;
  state.view = "chosen";
  render();
}

async function start(video: string) {
  state.notice = { text: "", bad: false };
  state.video = video;
  state.view = "running";
  state.progress = null;
  state.jobNote = "";
  render();
  try {
    await Service.StartJob(video, state.settings);
  } catch (e) {
    state.view = "home";
    state.notice = { text: errText(e), bad: true };
    render();
  }
}

async function transfer(run: () => Promise<string | void>) {
  state.notice = { text: "", bad: false };
  try {
    const id = await run();
    if (id) state.notice = { text: `Imported ${id}.`, bad: false };
  } catch (e) {
    state.notice = { text: errText(e), bad: true };
  }
  state.transferring = false;
  state.transfer = null;
  await refresh();
}

async function saveSettings() {
  try {
    await Service.SaveSettings(state.settings);
  } catch {
    /* only the remembered choice is lost */
  }
}

async function act(el: HTMLElement) {
  if (el.dataset.act!.startsWith("voice-")) {
    if (el.dataset.act === "voice-from") state.tab = "voice";
    await voiceAct(el);
    return;
  }
  switch (el.dataset.act) {
    case "choose": {
      const p = await Service.ChooseVideo();
      if (p) pick(p);
      break;
    }
    case "generate":
      await start(state.video);
      break;
    case "style":
      state.settings.style = el.dataset.style!;
      render();
      await saveSettings();
      break;
    case "lang":
      state.settings.lang = el.dataset.lang!;
      render();
      await saveSettings();
      break;
    case "asr":
      state.settings.asr = el.dataset.asr!;
      state.notice = { text: "", bad: false };
      render();
      await saveSettings();
      break;
    case "claude":
      await checkClaude();
      break;
    case "update":
      await checkUpdate();
      break;
    case "release":
      await Service.OpenRelease();
      break;
    case "download":
      state.transferring = true;
      render();
      await transfer(() => Service.DownloadModels(state.settings));
      break;
    case "import":
      await transfer(() => Service.ImportModel());
      break;
    case "refresh":
      await refresh();
      break;
    case "cancel":
      await Service.Cancel();
      break;
    case "reveal":
      await Service.Reveal(el.dataset.path!);
      break;
    case "again":
      await start(state.video);
      break;
    case "home":
      state.view = "home";
      state.notice = { text: "", bad: false };
      await refresh();
      break;
  }
}

document.addEventListener("click", (ev) => {
  const el = (ev.target as HTMLElement).closest<HTMLElement>("[data-act]");
  if (el && !(el as HTMLButtonElement).disabled) {
    act(el).catch((e) => {
      if (state.tab === "voice") voice.notice = { text: errText(e), bad: true };
      else state.notice = { text: errText(e), bad: true };
      render();
    });
  }
});

$("tabs").addEventListener("click", (ev) => {
  const b = (ev.target as HTMLElement).closest<HTMLButtonElement>("button[data-tab]");
  if (!b || b.dataset.tab === state.tab) return;
  state.tab = b.dataset.tab as "subs" | "voice";
  render();
});

$("engine").addEventListener("click", async (ev) => {
  const b = (ev.target as HTMLElement).closest<HTMLButtonElement>("button[data-engine]");
  if (!b || b.disabled || b.dataset.engine === state.settings.engine) return;
  state.settings.engine = b.dataset.engine!;
  state.notice = { text: "", bad: false };
  if (state.view !== "running" && state.view !== "chosen") state.view = "home";
  render();
  await saveSettings();
  if (state.settings.engine === "claude" && !state.claude) await checkClaude();
});

/* ---------- events from Go ---------- */

Events.On(Ev.FilesDropped, (ev) => {
  const files = ev.data ?? [];
  if (state.tab === "voice") {
    voiceDrop(files);
    return;
  }
  if (!files.length || busy()) return;
  if (!ready()) {
    state.view = "home";
    state.notice = { text: "Finish the setup first, then drop the video again.", bad: true };
    render();
    return;
  }
  pick(files[0]);
  if (files.length > 1) {
    state.notice = { text: `One video at a time: ${basename(files[0])} is ready. Drop the others one at a time.`, bad: false };
    render();
  }
});

Events.On(Ev.ModelProgress, (ev) => {
  state.transferring = true;
  state.transfer = ev.data;
  renderTab("subs");
});

Events.On(Ev.JobProgress, (ev) => {
  if (state.view !== "running") return;
  state.progress = ev.data;
  if (state.jobNote.startsWith("Loading")) state.jobNote = ""; // the model is ready once work moves
  renderTab("subs");
});

Events.On(Ev.JobStatus, (ev) => {
  state.jobNote = ev.data;
  if (state.view === "running") renderTab("subs");
});

Events.On(Ev.JobDone, (ev) => {
  state.done = ev.data;
  state.view = "done";
  renderTab("subs");
});

Events.On(Ev.JobFailed, (ev) => {
  state.failed = ev.data;
  state.view = "failed";
  renderTab("subs");
});

/* ---------- start ---------- */

initVoice({
  status: () => state.status,
  settings: () => state.settings,
  save: saveSettings,
  render: () => renderTab("voice"),
});
render();
refresh().then(async () => {
  if (state.settings.engine === "claude") await checkClaude();
});
checkUpdate().catch(() => { /* the version line just stays empty */ });
