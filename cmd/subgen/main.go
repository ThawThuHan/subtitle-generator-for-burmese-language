// Command subgen is the M0 spike CLI: video → English + Burmese SRT, fully local.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

const usage = `subgen — offline English → Burmese subtitles

Usage:
  subgen models list                    show models and whether they are downloaded
  subgen models pull [--mt ID[,ID]]     download VAD + ASR + translation model(s)
  subgen run [flags] VIDEO...           write VIDEO.en.srt and VIDEO.my.srt next to each video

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
