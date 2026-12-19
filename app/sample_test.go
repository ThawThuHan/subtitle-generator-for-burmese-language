package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSampleLine(t *testing.T) {
	dir := t.TempDir()
	my := filepath.Join(dir, "v.my.srt")
	en := filepath.Join(dir, "v.en.srt")
	os.WriteFile(my, []byte("\ufeff1\r\n00:00:01,000 --> 00:00:03,000\r\nမင်္ဂလာပါ\r\n\r\n"+
		"2\r\n00:00:04,000 --> 00:00:06,000\r\nဒီနေ့ လက်ဖက်ရည် အကြောင်း\r\nပြောပြပါမယ်။\r\n\r\n"+
		"3\r\n00:00:07,000 --> 00:00:09,000\r\nကျေးဇူးပါ\r\n"), 0o644)
	os.WriteFile(en, []byte("1\n00:00:01,000 --> 00:00:03,000\nHello.\n\n"+
		"2\n00:00:04,000 --> 00:00:05,000\nToday I'll tell you\n\n"+
		"3\n00:00:05,000 --> 00:00:06,000\nabout tea.\n\n"+
		"4\n00:00:07,000 --> 00:00:09,000\nThanks.\n"), 0o644)

	gotMy, gotEn := sampleLine(my, en)
	if gotMy != "ဒီနေ့ လက်ဖက်ရည် အကြောင်း ပြောပြပါမယ်။" || gotEn != "Today I'll tell you" {
		t.Errorf("got %q / %q", gotMy, gotEn)
	}
	if m, e := sampleLine(filepath.Join(dir, "missing"), en); m != "" || e != "" {
		t.Errorf("missing file: got %q / %q", m, e)
	}
}
