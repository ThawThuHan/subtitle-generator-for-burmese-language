package main

import (
	"os"
	"strings"
)

type srtCue struct {
	start string // "00:01:02,500": fixed width, so it sorts as text
	text  string
}

// readCues reads the start time and text of each cue in an SRT file.
func readCues(path string) []srtCue {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	s := strings.TrimPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\ufeff")
	var cues []srtCue
	for block := range strings.SplitSeq(s, "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		if len(lines) < 3 {
			continue
		}
		start, _, ok := strings.Cut(lines[1], " --> ")
		if !ok {
			continue
		}
		cues = append(cues, srtCue{start: strings.TrimSpace(start), text: strings.Join(lines[2:], " ")})
	}
	return cues
}

// sampleLine picks a Burmese subtitle about a third of the way in, and the English one shown
// at the same moment, for the finished screen.
func sampleLine(burmeseSRT, englishSRT string) (my, en string) {
	mys, ens := readCues(burmeseSRT), readCues(englishSRT)
	if len(mys) == 0 {
		return "", ""
	}
	pick := mys[len(mys)/3]
	for _, c := range mys[len(mys)/3:] { // prefer a full-looking line
		if n := len([]rune(c.text)); n >= 15 && n <= 60 {
			pick = c
			break
		}
	}
	for _, c := range ens {
		if c.start > pick.start {
			break
		}
		en = c.text
	}
	return pick.text, en
}
