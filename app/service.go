package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThawThuHan/thawburmesesub-engine/engine"
	"github.com/ThawThuHan/thawburmesesub-engine/models"
	"github.com/ThawThuHan/thawburmesesub-engine/pipeline"
	"github.com/ThawThuHan/thawburmesesub-engine/translate"
	"github.com/ThawThuHan/thawburmesesub-engine/voice"
	"github.com/wailsapp/wails/v3/pkg/application"

	"thaw-burmese-subtitle/internal/appdirs"
	"thaw-burmese-subtitle/internal/update"
)

// VideoExts are the video types the app accepts (F1).
var VideoExts = []string{".mp4", ".mkv", ".mov", ".webm", ".avi"}

// Events sent to the page. Their data types are registered so the page gets typed bindings.
const (
	evFilesDropped = "files-dropped"  // []string
	evModelProg    = "model:progress" // Transfer
	evJobProgress  = "job:progress"   // JobProgress
	evJobStatus    = "job:status"     // string
	evJobDone      = "job:done"       // JobDone
	evJobFailed    = "job:failed"     // JobFailed
)

func init() {
	application.RegisterEvent[[]string](evFilesDropped)
	application.RegisterEvent[Transfer](evModelProg)
	application.RegisterEvent[JobProgress](evJobProgress)
	application.RegisterEvent[string](evJobStatus)
	application.RegisterEvent[JobDone](evJobDone)
	application.RegisterEvent[JobFailed](evJobFailed)
}

// Settings are the user's last choices, kept between app starts.
type Settings struct {
	Engine string `json:"engine"` // "local" (offline) or "claude" (online)
	Lang   string `json:"lang"`   // the video's language: a code in engine.Languages
	ASR    string `json:"asr"`    // speech recognition model id
	Style  string `json:"style"`  // offline only: "spoken" or "written"
	Voice  string `json:"voice"`  // who reads the voice-over: a name in voice.Voices
}

// LanguageInfo is a language a video can be in.
type LanguageInfo struct {
	Code  string `json:"code"`  // also in the subtitle file's name: <name>.<code>.srt
	Name  string `json:"name"`  // "Chinese (Mandarin)"
	Short string `json:"short"` // "Chinese"
}

// ModelInfo describes one model file for the setup panel.
type ModelInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"` // what it does, in plain words
	Size        int64  `json:"size"`
	Installed   bool   `json:"installed"`
	OfflineOnly bool   `json:"offlineOnly"` // needed only for offline translation
	Speech      bool   `json:"speech"`      // a speech recognition model: only the chosen one is needed
	Choice      string `json:"choice"`      // speech models: the name the page shows, e.g. "Accurate"
	Note        string `json:"note"`        // speech models: what choosing it means
}

// speechNames are the page's names for the speech recognition models.
var speechNames = map[string][2]string{
	"whisper-large-v3-turbo-q5_0": {"Fast", "Quick. Good for clear speech."},
	"whisper-large-v3-q5_0":       {"Accurate", "Slower, but makes fewer mistakes with music, noise and accents."},
}

// ToolInfo is a program the app runs.
type ToolInfo struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Path  string `json:"path"` // "" when not found
	For   string `json:"for"`  // "both", "local" or "claude"
}

// Status is everything the page needs to decide what to show.
type Status struct {
	Settings  Settings       `json:"settings"`
	Languages []LanguageInfo `json:"languages"`
	Voices    []VoiceInfo    `json:"voices"`
	Models    []ModelInfo    `json:"models"`
	Tools     []ToolInfo     `json:"tools"`
	ModelsDir string         `json:"modelsDir"`
	Busy      string         `json:"busy"` // "", "download", "job" or "voice"
}

// ClaudeInfo says whether online translation can be used, and what was checked: the claude
// program the app runs can differ from the one in Terminal or in an editor, so the page
// shows which one it is, its version and its account.
type ClaudeInfo struct {
	Installed bool   `json:"installed"`
	LoggedIn  bool   `json:"loggedIn"`
	Plan      string `json:"plan"`
	Problem   string `json:"problem"`   // why it can't be used, in plain words; "" when ready
	Path      string `json:"path"`      // the claude program; "" when none was found
	Version   string `json:"version"`   // its version; "" when it did not say
	Checked   bool   `json:"checked"`   // it answered the sign-in check
	Account   string `json:"account"`   // the signed-in account's email
	Org       string `json:"org"`       // the account's organization
	Method    string `json:"method"`    // how it is signed in, in plain words
	ExpiresAt string `json:"expiresAt"` // when the login ends (RFC 3339); "" when not reported
}

// UpdateInfo is what the update check found.
type UpdateInfo struct {
	Current string `json:"current"` // this app's version; "dev" for a build made from source
	Latest  string `json:"latest"`  // the newest release; "" when GitHub couldn't be asked
	Newer   bool   `json:"newer"`   // Latest is newer than Current
}

// Transfer is the progress of a model download or import.
type Transfer struct {
	ID    string `json:"id"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Index int    `json:"index"` // which of Count files
	Count int    `json:"count"`
}

// JobProgress is sent while a video is being processed (F6).
type JobProgress struct {
	Stage         int     `json:"stage"` // 0 audio, 1 speech to text, 2 translate, 3 save
	StageFraction float64 `json:"stageFraction"`
	Overall       float64 `json:"overall"`
	Elapsed       float64 `json:"elapsed"` // seconds
	ETA           float64 `json:"eta"`     // seconds left; 0 while unknown
	Detail        string  `json:"detail"`
}

// JobDone is sent when the subtitles are written.
type JobDone struct {
	Video      string  `json:"video"`
	SourceSRT  string  `json:"sourceSrt"` // in the video's language
	BurmeseSRT string  `json:"burmeseSrt"`
	Sentences  int     `json:"sentences"`
	Cues       int     `json:"cues"`
	Media      float64 `json:"media"`   // video length, seconds
	Elapsed    float64 `json:"elapsed"` // seconds
	LogPath    string  `json:"logPath"`
	SampleMy   string  `json:"sampleMy"`  // one Burmese subtitle from the result, to show
	SampleSrc  string  `json:"sampleSrc"` // the subtitle in the video's language shown at the same moment
}

// JobFailed is sent when a video could not be finished.
type JobFailed struct {
	Video     string `json:"video"`
	Message   string `json:"message"`
	LogPath   string `json:"logPath"` // "" if the job never started
	Cancelled bool   `json:"cancelled"`
}

// Service is what the page calls. Only one long task (a download, a video or a voice-over) runs at a time;
// Cancel stops it.
type Service struct {
	eng       *engine.Engine
	dataDir   string
	modelsDir string
	pathReady chan struct{} // closed once the login-shell PATH is in place

	mu          sync.Mutex
	busy        string
	cancel      context.CancelFunc
	idle        chan struct{} // closed when the current task ends
	releasePage string        // the newest release's page, once the update check found it
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.pathReady = make(chan struct{})
	go func() { // a login shell can take a moment; don't hold up the window for it
		engine.UseLoginPath()
		close(s.pathReady)
	}()
	var err error
	if s.dataDir, err = appdirs.DataDir(); err != nil {
		return err
	}
	if s.modelsDir, err = appdirs.ModelsDir(); err != nil {
		return err
	}
	jobsDir, err := appdirs.JobsDir()
	if err != nil {
		return err
	}
	s.eng, err = engine.New(engine.Config{ModelsDir: s.modelsDir, JobsDir: jobsDir})
	return err
}

// ServiceShutdown stops a running task and the offline translation model.
func (s *Service) ServiceShutdown() error {
	s.mu.Lock()
	idle := s.idle
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	if idle != nil {
		select { // let ffmpeg and whisper be stopped before the app exits
		case <-idle:
		case <-time.After(5 * time.Second):
		}
	}
	if s.eng != nil {
		s.eng.Close()
	}
	return nil
}

// begin marks the start of a long task, or says why one can't start.
func (s *Service) begin(kind string) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy != "" {
		return nil, nil, fmt.Errorf("please wait: a %s is still running", map[string]string{"download": "model download", "job": "video", "voice": "voice-over"}[s.busy])
	}
	ctx, cancel := context.WithCancel(context.Background())
	idle := make(chan struct{})
	s.busy, s.cancel, s.idle = kind, cancel, idle
	return ctx, func() {
		cancel()
		s.mu.Lock()
		s.busy, s.cancel, s.idle = "", nil, nil
		s.mu.Unlock()
		close(idle)
	}, nil
}

// Cancel stops the running download, import or video.
func (s *Service) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

// Status reports models, programs and saved settings.
func (s *Service) Status() Status {
	<-s.pathReady
	st := Status{Settings: s.loadSettings(), Voices: voiceInfos(), ModelsDir: s.modelsDir}
	for _, l := range engine.Languages {
		short, _, _ := strings.Cut(l.Name, " (")
		st.Languages = append(st.Languages, LanguageInfo{Code: l.Code, Name: l.Name, Short: short})
	}
	s.mu.Lock()
	st.Busy = s.busy
	s.mu.Unlock()

	labels := map[models.Role]string{
		models.RoleVAD:   "Speech detection",
		models.RoleASR:   "Speech recognition",
		models.RoleMT:    "Offline translation (Burmese)",
		models.RoleNames: "Name list (offline translation)",
	}
	needLocal, _ := s.eng.NeededModels(engine.Local, st.Settings.ASR)
	needOnline, _ := s.eng.NeededModels(engine.Claude, st.Settings.ASR)
	var list []models.Model
	for _, m := range needLocal {
		if m.Role == models.RoleASR { // every choice, so the page can offer them
			list = append(list, s.eng.Manifest().ByRole(models.RoleASR)...)
		} else {
			list = append(list, m)
		}
	}
	for _, m := range list {
		info := ModelInfo{
			ID: m.ID, Label: labels[m.Role], Size: m.Size,
			Installed:   models.Installed(s.modelsDir, m),
			OfflineOnly: m.Role != models.RoleASR && !slices.ContainsFunc(needOnline, func(o models.Model) bool { return o.ID == m.ID }),
			Speech:      m.Role == models.RoleASR,
		}
		if info.Speech {
			name := speechNames[m.ID]
			info.Choice, info.Note = cmp.Or(name[0], m.ID), name[1]
		}
		st.Models = append(st.Models, info)
	}
	for _, t := range []ToolInfo{
		{Name: "ffmpeg", Label: "Audio extraction (ffmpeg)", For: "both"},
		{Name: "whisper-cli", Label: "Speech recognition (whisper.cpp)", For: "both"},
		{Name: "llama-server", Label: "Offline translation (llama.cpp)", For: engine.Local},
		{Name: "claude", Label: "Online translation (Claude Code)", For: engine.Claude},
	} {
		t.Path, _ = engine.FindTool(t.Name)
		st.Tools = append(st.Tools, t)
	}
	return st
}

// ClaudeStatus checks whether Claude Code is installed and signed in. It sends nothing to
// Claude.
func (s *Service) ClaudeStatus() ClaudeInfo {
	<-s.pathReady
	bin, err := engine.FindTool("claude")
	if err != nil {
		return ClaudeInfo{Problem: "Claude Code is not installed on this computer."}
	}
	info := ClaudeInfo{Installed: true, Path: bin}
	ctx := context.Background()
	version := make(chan string, 1)
	go func() {
		v, _ := translate.ClaudeVersion(ctx, bin) // only shown; the sign-in check decides
		version <- v
	}()
	l, err := translate.ClaudeStatus(ctx, bin)
	info.Version = <-version
	if err != nil {
		info.Problem = "Couldn't check the Claude Code sign-in: " + firstLine(err.Error())
		return info
	}
	info.Checked, info.LoggedIn, info.Plan = true, l.LoggedIn, l.Plan
	if !l.LoggedIn {
		info.Problem = fmt.Sprintf(`Claude Code is not signed in. Open Terminal, run "%s", type /login and sign in with your Claude account.`, bin)
		return info
	}
	info.Account, info.Org, info.ExpiresAt = l.Email, l.OrgName, l.ExpiresAt
	info.Method = l.AuthMethod
	if l.AuthMethod == "claude.ai" {
		info.Method = "Claude account"
	}
	return info
}

// CheckUpdate asks GitHub whether a newer release of the app is out. The request carries
// nothing about the user or their videos. A build made from source doesn't ask; without
// internet, Latest stays "".
func (s *Service) CheckUpdate() UpdateInfo {
	info := UpdateInfo{Current: appVersion}
	if appVersion == "dev" {
		return info
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r, err := update.Latest(ctx, http.DefaultClient, update.LatestURL)
	if err != nil {
		return info
	}
	s.mu.Lock()
	s.releasePage = r.Page
	s.mu.Unlock()
	info.Latest, info.Newer = r.Version, update.Newer(r.Version, appVersion)
	return info
}

// OpenRelease opens the newest release's page in the browser, where the downloads are, or
// the list of releases before the update check has found it.
func (s *Service) OpenRelease() error {
	s.mu.Lock()
	page := cmp.Or(s.releasePage, update.ReleasesPage)
	s.mu.Unlock()
	return application.Get().Browser.OpenURL(page)
}

// SaveSettings remembers the user's choices.
func (s *Service) SaveSettings(st Settings) error {
	st = s.normalize(st)
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dataDir, "settings.json"), data, 0o644)
}

func (s *Service) loadSettings() Settings {
	var st Settings
	if data, err := os.ReadFile(filepath.Join(s.dataDir, "settings.json")); err == nil {
		_ = json.Unmarshal(data, &st)
	}
	return s.normalize(st)
}

// normalize replaces unknown or missing choices with the defaults.
func (s *Service) normalize(st Settings) Settings {
	if st.Engine != engine.Claude {
		st.Engine = engine.Local
	}
	if _, ok := engine.LanguageName(st.Lang); !ok || st.Lang == "" {
		st.Lang = engine.Languages[0].Code
	}
	if m, err := s.eng.ASRModel(st.ASR); err == nil { // "" is the default model
		st.ASR = m.ID
	} else {
		st.ASR = s.eng.Manifest().Default(models.RoleASR).ID
	}
	if st.Style != translate.StyleWritten {
		st.Style = translate.StyleSpoken
	}
	if !slices.ContainsFunc(voice.Voices, func(v voice.Voice) bool { return v.Name == st.Voice }) {
		st.Voice = voice.Voices[0].Name
	}
	return st
}

// DownloadModels downloads the models these choices still need (the engine and speech
// model), resuming any unfinished download, and checks each file's SHA-256 (F7).
func (s *Service) DownloadModels(st Settings) error {
	ctx, done, err := s.begin("download")
	if err != nil {
		return err
	}
	defer done()
	st = s.normalize(st)
	need, err := s.eng.NeededModels(st.Engine, st.ASR)
	if err != nil {
		return err
	}
	var missing []models.Model
	for _, m := range need {
		if !models.Installed(s.modelsDir, m) {
			missing = append(missing, m)
		}
	}
	for i, m := range missing {
		err := models.Download(ctx, http.DefaultClient, s.modelsDir, m, s.transferProgress(m, i, len(missing)))
		if err != nil {
			if ctx.Err() != nil {
				return errors.New("download stopped; it will continue from where it stopped next time")
			}
			return fmt.Errorf("couldn't download %s: %s. Check the internet connection and try again; it will continue from where it stopped", m.ID, firstLine(err.Error()))
		}
	}
	return nil
}

// ImportModel copies a model file the user already has, after checking it is the right
// file. It returns the model's id, or "" if the user closed the file dialog.
func (s *Service) ImportModel() (string, error) {
	path, err := application.Get().Dialog.OpenFile().
		SetTitle("Import a model file").
		CanChooseFiles(true).
		PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	var m models.Model
	found := false
	for _, x := range s.eng.Manifest().Models {
		if x.Size == fi.Size() {
			m, found = x, true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("%s is not one of the model files this app uses", filepath.Base(path))
	}
	ctx, done, err := s.begin("download")
	if err != nil {
		return "", err
	}
	defer done()
	if err := models.Import(ctx, path, s.modelsDir, m, s.transferProgress(m, 0, 1)); err != nil {
		if ctx.Err() != nil {
			return "", errors.New("import stopped")
		}
		return "", err
	}
	return m.ID, nil
}

// transferProgress sends model progress to the page at most five times a second.
func (s *Service) transferProgress(m models.Model, i, n int) models.ProgressFunc {
	var last time.Time
	return func(done, total int64) {
		if done < total && time.Since(last) < 200*time.Millisecond {
			return
		}
		last = time.Now()
		application.Get().Event.Emit(evModelProg, Transfer{ID: m.ID, Done: done, Total: total, Index: i, Count: n})
	}
}

// ChooseVideo shows a file dialog for one video. It returns "" if the user closed it.
func (s *Service) ChooseVideo() (string, error) {
	return application.Get().Dialog.OpenFile().
		SetTitle("Choose a video").
		CanChooseFiles(true).
		AddFilter("Videos", "*"+strings.Join(VideoExts, ";*")).
		PromptForSingleSelection()
}

// StartJob makes subtitles in the video's language and in Burmese, next to the video. Progress,
// the result or the failure arrive as events; StartJob returns once the work has started.
func (s *Service) StartJob(video string, st Settings) error {
	if !slices.Contains(VideoExts, strings.ToLower(filepath.Ext(video))) {
		return fmt.Errorf("%s is not a video this app can read (use %s)", filepath.Base(video), strings.Join(VideoExts, ", "))
	}
	if fi, err := os.Stat(video); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("can't open %s", video)
	}
	<-s.pathReady
	st = s.normalize(st)
	_ = s.SaveSettings(st)
	app := application.Get()
	opts := engine.Options{
		Engine: st.Engine,
		Lang:   st.Lang,
		ASR:    st.ASR,
		Style:  st.Style,
		Status: func(msg string) { app.Event.Emit(evJobStatus, msg) },
	}
	if err := s.eng.Check(opts); err != nil {
		var miss *engine.MissingError
		if errors.As(err, &miss) {
			return errors.New("setup isn't finished: " + strings.TrimPrefix(miss.Error(), "missing: ") + " missing")
		}
		return err
	}
	ctx, done, err := s.begin("job")
	if err != nil {
		return err
	}
	go func() {
		defer done()
		t0 := time.Now()
		res, err := s.eng.Run(ctx, video, opts, func(p pipeline.Progress) {
			app.Event.Emit(evJobProgress, JobProgress{
				Stage: int(p.Stage), StageFraction: p.StageFraction, Overall: p.Overall,
				Elapsed: p.Elapsed.Seconds(), ETA: p.ETA.Seconds(), Detail: p.Detail,
			})
		})
		if err != nil {
			f := JobFailed{Video: video, Message: firstLine(err.Error()), Cancelled: ctx.Err() != nil}
			if res != nil {
				f.LogPath = res.LogPath
			}
			app.Event.Emit(evJobFailed, f)
			return
		}
		d := JobDone{
			Video: video, SourceSRT: res.SourceSRT, BurmeseSRT: res.BurmeseSRT,
			Sentences: res.Sentences, Cues: res.Cues, Media: res.MediaDuration.Seconds(),
			Elapsed: time.Since(t0).Seconds(), LogPath: res.LogPath,
		}
		d.SampleMy, d.SampleSrc = sampleLine(res.BurmeseSRT, res.SourceSRT)
		app.Event.Emit(evJobDone, d)
	}()
	return nil
}

// Reveal shows a file in Finder or Explorer.
func (s *Service) Reveal(path string) error {
	return application.Get().Env.OpenFileManager(path, true)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return cmp.Or(s, "unknown error")
}
