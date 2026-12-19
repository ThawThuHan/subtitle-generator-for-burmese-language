// Command subgen is the command-line tool: video → an SRT in the video's language + a Burmese SRT.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

const usage = `subgen — Burmese subtitles for English, Chinese and Japanese videos

Usage:
  subgen models list                    show models and whether they are downloaded
  subgen models pull [--mt ID[,ID]]     download VAD + ASR + translation model(s)
  subgen run [flags] VIDEO...           write VIDEO.en.srt and VIDEO.my.srt next to each video
                                        (--lang zh or ja: VIDEO.zh.srt or VIDEO.ja.srt)

Run "subgen run -h" for run flags.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "models":
		err = modelsCmd(ctx, os.Args[2:])
	case "run":
		err = runCmd(ctx, os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
