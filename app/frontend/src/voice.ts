// The Voice-over tab: a Burmese subtitle file read aloud by Google's text-to-speech.
import { Events } from "@wailsio/runtime";
import { Service } from "../bindings/thaw-burmese-subtitle/app/index.js";
import type { KeyInfo, Settings, Status, VoiceDone, VoiceFailed, VoiceProgress } from "../bindings/thaw-burmese-subtitle/app/index.js";
import * as Ev from "../bindings/events/index.js";
import { $, basename, clock, errText, esc, setSubtitle } from "./main.js";

// "chosen": a subtitle file is picked and waits for Generate.
type View = "home" | "chosen" | "running" | "done" | "failed";

export const voice = {
  view: "home" as View,
  srt: "",
  key: null as KeyInfo | null, // null until the saved key was looked up
  editing: false, // the key field is open to change a saved key
  checking: false, // Google is checking a new key
  keyError: "",
  progress: null as VoiceProgress | null,
  note: "",
  done: null as VoiceDone | null,
  failed: null as VoiceFailed | null,
  notice: { text: "", bad: false },
};

// What the tab needs from the rest of the page.
interface Page {
  status: () => Status | null;
  settings: () => Settings;
  save: () => Promise<void>;
  render: () => void; // redraws if this tab is shown
}
let page: Page;

const askKey = () => !!voice.key && (!voice.key.saved || voice.editing);
const ready = () => !!voice.key?.saved && !voice.editing;

/* ---------- rendering ---------- */

export function renderVoiceScreen() {
  const screen = $("screen");
  const center = $("screen-center");
  screen.classList.toggle("accepts", ready() && voice.view !== "running");
  screen.classList.toggle("failed", voice.view === "failed" && !voice.failed?.cancelled);
  screen.classList.toggle("compact", askKey() && voice.view !== "running");
  $("screen-file").textContent = voice.view === "home" ? "" : basename(voice.srt);
  center.innerHTML = "";
  let fill = 0;

  if (askKey() && voice.view !== "running") {
    setSubtitle("Google API key ထည့်ပါ", voice.key!.saved ? "Enter another Google API key below" : "Add your Google API key below first");
  } else switch (voice.view) {
    case "home":
      if (!voice.key) {
        setSubtitle("", "");
        break;
      }
      center.innerHTML = `<button class="btn" data-act="voice-choose">Choose Burmese subtitles</button>
        <p class="hint">an srt file, such as name.my.srt</p>`;
      setSubtitle("မြန်မာစာတန်းထိုးဖိုင်ကို ဒီမှာ ဆွဲထည့်ပါ", "Drop a Burmese subtitle file here");
      break;
    case "chosen":
      center.innerHTML = `<button class="btn primary" data-act="voice-generate">Generate voice-over</button>
        <button class="link" data-act="voice-choose">Choose another file</button>`;
      setSubtitle("အသံဖိုင် ထုတ်ဖို့ အသင့်ဖြစ်ပါပြီ", "Ready to make the voice-over");
      break;
    case "running":
      setSubtitle("စာတန်းထိုးတွေကို အသံထွက်ဖတ်နေပါတယ်", "Reading the subtitles aloud");
      if (voice.progress?.total) fill = voice.progress.done / voice.progress.total;
      break;
    case "done":
      setSubtitle("အသံဖိုင် အသင့်ဖြစ်ပါပြီ", "The voice-over is ready");
      fill = 1;
      break;
    case "failed":
      if (voice.failed?.cancelled) setSubtitle("ရပ်လိုက်ပါပြီ", "Stopped");
      else setSubtitle("အဆင်မပြေ ဖြစ်သွားပါတယ်", "Couldn't finish");
      if (voice.progress?.total) fill = voice.progress.done / voice.progress.total;
      break;
  }
  $("scrub-fill").style.width = `${(fill * 100).toFixed(1)}%`;
}

export function renderVoicePanel() {
  // Keep a half-typed key when something else redraws the panel.
  const old = document.getElementById("key-input") as HTMLInputElement | null;
  const typed = old?.value ?? "";
  const focused = !!old && document.activeElement === old;

  let html = voice.notice.text ? `<p class="${voice.notice.bad ? "bad" : ""}">${esc(voice.notice.text)}</p>` : "";
  if (voice.view === "running") html += runningPanel();
  else if (askKey()) html += keyForm();
  else if (voice.view === "done") html += donePanel();
  else if (voice.view === "failed") html += failedPanel();
  else html += homePanel();
  $("panel").innerHTML = html;

  const input = document.getElementById("key-input") as HTMLInputElement | null;
  if (input && old) {
    input.value = typed;
    if (focused) input.focus();
  }
}

function keyForm(): string {
  const off = voice.checking ? " disabled" : "";
  return `<h2>Google API key</h2>
    <p class="muted">The voice is made by Google, using your own key.
      <button class="link" data-act="voice-key-page">Get a key from Google</button></p>
    <form class="key-form" id="key-form">
      <input id="key-input" type="password" aria-label="Google API key" placeholder="Paste your key here"
        autocomplete="off" spellcheck="false"${off}/>
      <button type="submit" class="btn primary"${off}>${voice.checking ? "Checking…" : "Save key"}</button>
      ${voice.key?.saved ? `<button type="button" class="btn" data-act="voice-key-cancel"${off}>Cancel</button>` : ""}
    </form>
    ${voice.keyError ? `<p class="bad">${esc(voice.keyError)}</p>` : ""}
    <p class="muted small">The key is checked with Google, then kept in ${navigator.userAgent.includes("Mac") ? "your Mac's Keychain" : "Windows Credential Manager"}.
      You can change or remove it at any time.</p>`;
}

function homePanel(): string {
  if (!voice.key) return `<p class="muted">Loading…</p>`;
  const voices = page.status()?.voices ?? [];
  const cur = voices.find((v) => v.name === page.settings().voice) ?? voices[0];
  return `<div class="row">
      <span>Voice</span>
      <div class="seg" role="radiogroup" aria-label="Voice">
        ${voices.map((v) => `<button type="button" role="radio" data-act="voice-pick" data-voice="${esc(v.name)}" aria-checked="${v.name === cur?.name}">${esc(v.name)}</button>`).join("")}
      </div>
    </div>
    <p class="muted small">${esc(cur?.note ?? "")}</p>
    <div class="row">
      <span>Google API key</span>
      <span class="key">••••${esc(voice.key.hint)}</span>
      <button class="link" data-act="voice-key-change">Change</button>
      <button class="link" data-act="voice-key-remove">Remove</button>
    </div>
    <p class="muted small">Only the subtitle text is sent to Google; the video stays on this computer. Google charges your key
      for the speech. With a free key, Google may use the text to improve its products.</p>
    <p class="muted small">The voice-over is saved next to the subtitles, as <i>name</i>.my.wav. Each sentence starts at its
      subtitle's time, so put the file at the start of the video in your video editor.</p>`;
}

function runningPanel(): string {
  const p = voice.progress;
  let out = p?.total
    ? `<p>${p.done} of ${p.total} sentences</p><p class="muted">${clock(p.elapsed)} elapsed</p>`
    : `<p class="muted">Starting…</p>`;
  if (voice.note) out += `<p class="muted small">${esc(voice.note)}</p>`;
  return out + `<div class="actions"><button class="btn" data-act="voice-stop">Stop</button>
    <span class="muted small">Finished sentences are kept, so it can continue later.</span></div>`;
}

function donePanel(): string {
  const d = voice.done!;
  let out = `<h2>The voice-over is ready</h2>
    <ul class="list files"><li><span class="name">${esc(basename(d.path))}</span>
      <button class="btn" data-act="reveal" data-path="${esc(d.path)}">Show in folder</button></li></ul>
    <p class="muted">${d.sentences} sentences, ${clock(d.length)} long. Took ${clock(d.elapsed)}.</p>`;
  if (d.late >= 1) {
    out += `<p class="muted small">Some subtitles have more words than fit their time, so a sentence starts up to
      ${d.late.toFixed(1)} seconds late. Shorter text in those subtitles fixes it.</p>`;
  }
  const skipped = d.skipped ?? [];
  if (skipped.length) {
    const more = skipped.length > 8 ? ` and ${skipped.length - 8} more` : "";
    out += `<p class="bad">Google gave no speech for ${skipped.length === 1 ? "one sentence" : `${skipped.length} sentences`}
      (at ${esc(skipped.slice(0, 8).join(", "))}${more}). That part is silent.</p>`;
  }
  return out + `<p class="muted small">If you edit the subtitles, generate again: only the changed sentences are made again.</p>
    <div class="actions"><button class="btn primary" data-act="voice-again">Generate again</button>
      <button class="btn" data-act="voice-home">Change the voice or file</button></div>`;
}

function failedPanel(): string {
  const f = voice.failed!;
  let out = f.cancelled
    ? `<p>Stopped. The finished sentences are kept, so starting again continues from there.</p>`
    : `<p class="bad">Couldn't finish the voice-over.</p><p class="muted small">${esc(f.message)}</p>`;
  out += `<div class="actions"><button class="btn primary" data-act="voice-again">${f.cancelled ? "Continue" : "Try again"}</button>`;
  if (!f.cancelled) out += `<button class="btn" data-act="voice-key-change">Change the API key</button>`;
  return out + `<button class="link" data-act="voice-home">Choose another file</button></div>`;
}

/* ---------- actions ---------- */

function pick(srt: string) {
  voice.srt = srt;
  voice.view = "chosen";
  voice.notice = { text: "", bad: false };
  page.render();
}

async function start() {
  voice.view = "running";
  voice.progress = null;
  voice.note = "";
  voice.notice = { text: "", bad: false };
  page.render();
  try {
    await Service.StartVoice(voice.srt, page.settings().voice);
  } catch (e) {
    voice.view = "chosen";
    voice.notice = { text: errText(e), bad: true };
    page.render();
  }
}

async function saveKey(key: string) {
  voice.checking = true;
  voice.keyError = "";
  page.render();
  try {
    voice.key = await Service.SaveGoogleKey(key);
    voice.editing = false;
    // Another key: a failure of the old one is no longer news.
    if (voice.view === "failed") voice.view = "chosen";
  } catch (e) {
    voice.keyError = errText(e);
  }
  voice.checking = false;
  page.render();
}

export async function voiceAct(el: HTMLElement) {
  switch (el.dataset.act) {
    case "voice-from": // from the finished subtitles
      if (voice.view === "running") page.render();
      else pick(el.dataset.path!);
      break;
    case "voice-choose": {
      const p = await Service.ChooseSubtitles();
      if (p) pick(p);
      break;
    }
    case "voice-pick":
      page.settings().voice = el.dataset.voice!;
      page.render();
      await page.save();
      break;
    case "voice-generate":
    case "voice-again":
      await start();
      break;
    case "voice-stop":
      await Service.Cancel();
      break;
    case "voice-home":
      voice.view = voice.srt ? "chosen" : "home";
      voice.notice = { text: "", bad: false };
      page.render();
      break;
    case "voice-key-page":
      await Service.OpenKeyPage();
      break;
    case "voice-key-change":
      voice.editing = true;
      voice.keyError = "";
      page.render();
      document.getElementById("key-input")?.focus();
      break;
    case "voice-key-cancel":
      voice.editing = false;
      voice.keyError = "";
      page.render();
      break;
    case "voice-key-remove":
      await Service.RemoveGoogleKey();
      voice.key = await Service.GoogleKey();
      page.render();
      break;
  }
}

export function voiceDrop(files: string[]) {
  if (!files.length || voice.view === "running") return;
  const srt = files.find((f) => f.toLowerCase().endsWith(".srt"));
  if (!srt) voice.notice = { text: "Drop a subtitle file here (.srt). For a video, use the Subtitles tab.", bad: true };
  else if (!ready()) voice.notice = { text: "Add your Google API key first, then drop the file again.", bad: true };
  else {
    pick(srt);
    return;
  }
  page.render();
}

export function initVoice(p: Page) {
  page = p;

  document.addEventListener("submit", (ev) => {
    if ((ev.target as HTMLElement).id !== "key-form") return;
    ev.preventDefault();
    void saveKey((document.getElementById("key-input") as HTMLInputElement).value);
  });

  Events.On(Ev.VoiceProgress, (ev) => {
    if (voice.view !== "running") return;
    voice.progress = ev.data;
    voice.note = ""; // no longer waiting for Google
    page.render();
  });
  Events.On(Ev.VoiceStatus, (ev) => {
    voice.note = ev.data;
    page.render();
  });
  Events.On(Ev.VoiceDone, (ev) => {
    voice.done = ev.data;
    voice.view = "done";
    page.render();
  });
  Events.On(Ev.VoiceFailed, (ev) => {
    voice.failed = ev.data;
    voice.view = "failed";
    if (ev.data.badKey) {
      voice.editing = true;
      voice.keyError = ev.data.message;
    }
    page.render();
  });

  Service.GoogleKey().then((k) => { voice.key = k; }, (e) => {
    voice.key = { saved: false, hint: "" };
    voice.keyError = errText(e);
  }).finally(page.render);
}
