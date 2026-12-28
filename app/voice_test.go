package main

import (
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestGoogleKey(t *testing.T) {
	keyring.MockInit() // not the computer's own Keychain
	s := &Service{dataDir: t.TempDir()}
	if k, err := s.GoogleKey(); err != nil || k.Saved {
		t.Fatalf("no key yet: %+v, %v", k, err)
	}
	if err := s.StartVoice("movie.my.txt", "Charon"); err == nil {
		t.Error("started with a file that is not subtitles")
	}
	for _, bad := range []string{"  ", "two words", "သော့"} {
		if _, err := s.SaveGoogleKey(bad); err == nil {
			t.Errorf("saved %q", bad)
		}
	}
	const key = "AIzaExampleExampleab12"
	if err := keyring.Set(keyService, keyAccount, key); err != nil {
		t.Fatal(err)
	}
	k, err := s.GoogleKey()
	if err != nil || !k.Saved || k.Hint != "ab12" {
		t.Errorf("saved key: %+v, %v", k, err)
	}
	for range 2 { // removing it twice is fine
		if err := s.RemoveGoogleKey(); err != nil {
			t.Fatal(err)
		}
	}
	if k, _ := s.GoogleKey(); k.Saved {
		t.Error("the key is still there")
	}
}

func TestVoiceDirPerFile(t *testing.T) {
	s := &Service{dataDir: "/data"}
	a, b := s.voiceDir("/films/a.my.srt"), s.voiceDir("/films/b.my.srt")
	if a == b || a != s.voiceDir("/films/a.my.srt") || !strings.Contains(a, "voice") {
		t.Errorf("%s, %s", a, b)
	}
}
