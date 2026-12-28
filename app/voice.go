package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThawThuHan/thawburmesesub-engine/voice"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/zalando/go-keyring"
)

// The Google API key is kept in the Mac's Keychain or in Windows Credential Manager, never in
// settings.json, and never goes back to the page: that only gets its last letters.
const (
	keyService = "ThawBurmeseSub"
	keyAccount = "google-api-key"
	keyPage    = "https://aistudio.google.com/apikey"
)

// Events of the voice-over tab.
const (
	evVoiceProgress = "voice:progress" // VoiceProgress
	evVoiceStatus   = "voice:status"   // string
	evVoiceDone     = "voice:done"     // VoiceDone
	evVoiceFailed   = "voice:failed"   // VoiceFailed
)

func init() {
	application.RegisterEvent[VoiceProgress](evVoiceProgress)
	application.RegisterEvent[string](evVoiceStatus)
	application.RegisterEvent[VoiceDone](evVoiceDone)
	application.RegisterEvent[VoiceFailed](evVoiceFailed)
}

// VoiceInfo is a voice to choose from.
type VoiceInfo struct {
	Name string `json:"name"`
	Note string `json:"note"`
}

// KeyInfo says whether a Google API key is saved.
type KeyInfo struct {
	Saved bool   `json:"saved"`
	Hint  string `json:"hint"` // the key's last four letters
}

// VoiceProgress is sent while a voice-over is being made.
type VoiceProgress struct {
	Done    int     `json:"done"` // sentences
	Total   int     `json:"total"`
	Elapsed float64 `json:"elapsed"` // seconds
}

// VoiceDone is sent when the voice-over is written.
type VoiceDone struct {
	Path      string   `json:"path"`
	Sentences int      `json:"sentences"`
	Skipped   []string `json:"skipped"` // times of the sentences Google gave no speech for
	Length    float64  `json:"length"`  // seconds
	Late      float64  `json:"late"`    // the most a sentence starts after its subtitle, seconds
	Elapsed   float64  `json:"elapsed"` // seconds
}

// VoiceFailed is sent when a voice-over could not be finished.
type VoiceFailed struct {
	Message   string `json:"message"`
	BadKey    bool   `json:"badKey"` // Google doesn't accept the key: ask for another
	Cancelled bool   `json:"cancelled"`
}

func voiceInfos() []VoiceInfo {
	var out []VoiceInfo
	for _, v := range voice.Voices {
		out = append(out, VoiceInfo{Name: v.Name, Note: v.Note})
	}
	return out
}

// GoogleKey says whether a key is saved.
func (s *Service) GoogleKey() (KeyInfo, error) {
	key, err := savedKey()
	if err != nil {
		return KeyInfo{}, err
	}
	return keyInfo(key), nil
}

// SaveGoogleKey checks a key with Google and, if it works, saves it in place of the old one.
func (s *Service) SaveGoogleKey(key string) (KeyInfo, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return KeyInfo{}, errors.New("paste a Google API key first")
	}
	if strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return KeyInfo{}, errors.New("that doesn't look like a Google API key: it should be letters, digits and dashes, without spaces")
	}
	if err := voice.CheckKey(context.Background(), key); err != nil {
		return KeyInfo{}, sentence(err)
	}
	if err := keyring.Set(keyService, keyAccount, key); err != nil {
		return KeyInfo{}, fmt.Errorf("the key works, but this computer couldn't save it: %w", err)
	}
	return keyInfo(key), nil
}

// RemoveGoogleKey deletes the saved key from this computer.
func (s *Service) RemoveGoogleKey() error {
	if err := keyring.Delete(keyService, keyAccount); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("couldn't remove the key: %w", err)
	}
	return nil
}

// OpenKeyPage opens Google's page for making an API key.
func (s *Service) OpenKeyPage() error { return application.Get().Browser.OpenURL(keyPage) }

// savedKey returns the saved key, "" if there is none.
func savedKey() (string, error) {
	key, err := keyring.Get(keyService, keyAccount)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("couldn't read the saved Google API key: %w", err)
	}
	return key, nil
}

func keyInfo(key string) KeyInfo {
	if len(key) < 12 { // too short to show a part of it
		return KeyInfo{Saved: key != ""}
	}
	return KeyInfo{Saved: true, Hint: key[len(key)-4:]}
}

// ChooseSubtitles shows a file dialog for one subtitle file. It returns "" if the user closed it.
func (s *Service) ChooseSubtitles() (string, error) {
	return application.Get().Dialog.OpenFile().
		SetTitle("Choose Burmese subtitles").
		CanChooseFiles(true).
		AddFilter("Subtitles", "*.srt").
		PromptForSingleSelection()
}

// StartVoice makes a voice-over of a Burmese subtitle file, next to it. Progress, the result or
// the failure arrive as events; StartVoice returns once the work has started.
func (s *Service) StartVoice(srtPath, name string) error {
	if !strings.EqualFold(filepath.Ext(srtPath), ".srt") {
		return fmt.Errorf("%s is not a subtitle file (.srt)", filepath.Base(srtPath))
	}
	if fi, err := os.Stat(srtPath); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("can't open %s", srtPath)
	}
	key, err := savedKey()
	if err != nil {
		return err
	}
	if key == "" {
		return errors.New("add your Google API key first")
	}
	ctx, done, err := s.begin("voice")
	if err != nil {
		return err
	}
	app := application.Get()
	go func() {
		defer done()
		t0 := time.Now()
		res, err := voice.Run(ctx, voice.Job{
			SRT: srtPath, Voice: name, Key: key, CacheDir: s.voiceDir(srtPath),
			Status: func(msg string) { app.Event.Emit(evVoiceStatus, msg) },
			Progress: func(n, total int) {
				app.Event.Emit(evVoiceProgress, VoiceProgress{Done: n, Total: total, Elapsed: time.Since(t0).Seconds()})
			},
		})
		if err != nil {
			app.Event.Emit(evVoiceFailed, VoiceFailed{
				Message: sentence(err).Error(), BadKey: errors.Is(err, voice.ErrKey), Cancelled: ctx.Err() != nil,
			})
			return
		}
		d := VoiceDone{
			Path: res.Path, Sentences: res.Sentences, Skipped: []string{}, Length: res.Length.Seconds(),
			Late: res.Late.Seconds(), Elapsed: time.Since(t0).Seconds(),
		}
		for _, at := range res.Skipped {
			d.Skipped = append(d.Skipped, at.Truncate(time.Second).String())
		}
		app.Event.Emit(evVoiceDone, d)
	}()
	return nil
}

// voiceDir keeps a subtitle file's finished sentences. It goes by the file's path, so the
// sentences are found again after the file was edited.
func (s *Service) voiceDir(srtPath string) string {
	h := sha256.Sum256([]byte(srtPath))
	return filepath.Join(s.dataDir, "voice", hex.EncodeToString(h[:8]))
}

// sentence is an error's first line.
func sentence(err error) error { return errors.New(firstLine(err.Error())) }
