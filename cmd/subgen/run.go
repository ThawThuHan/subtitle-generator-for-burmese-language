package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/ThawThuHan/thawburmesesub-engine/engine"
	"github.com/ThawThuHan/thawburmesesub-engine/models"
	"github.com/ThawThuHan/thawburmesesub-engine/pipeline"

	"thaw-burmese-subtitle/internal/appdirs"
)

type runFlags struct {
	engine, lang, asr, mt, claudeModel, claudeBin, style string
	modelsDir, workDir, outDir                           string
	ffmpeg, whisperCLI, llamaServer                      string
	parallel, batch, threads                             int
	noGPU, bom, fresh, keepAudio                         bool
}

func runCmd(ctx context.Context, args []string) error {
	man, err := models.Load()
	if err != nil {
		return err
	}
	f, videos, err := parseRunFlags(man, args)
	if err != nil {
		return err
	}
	eng, err := engine.New(engine.Config{
		ModelsDir: f.modelsDir, JobsDir: f.workDir,
		FFmpeg: f.ffmpeg, WhisperCLI: f.whisperCLI, LlamaServer: f.llamaServer, ClaudeBin: f.claudeBin,
		MT: f.mt, Threads: f.threads, NoGPU: f.noGPU,
	})
	if err != nil {
		return err
	}
	defer eng.Close()

	var lastStatus string
	opts := engine.Options{
		Engine: f.engine, Lang: f.lang, ASR: f.asr, Style: f.style, ClaudeModel: f.claudeModel,
		Parallel: f.parallel, BatchSize: f.batch, OutDir: f.outDir,
		Fresh: f.fresh, BOM: f.bom, KeepAudio: f.keepAudio,
		Status: func(msg string) { // the same notice for every video is shown once
			if msg != lastStatus {
				fmt.Fprintln(os.Stderr, msg)
				lastStatus = msg
			}
		},
	}
	if err := eng.Check(opts); err != nil {
		return explainMissing(err, f)
	}
	if f.engine == engine.Claude && f.style != "" {
		fmt.Fprintln(os.Stderr, "note: --style applies to the offline engine; Claude always translates into spoken Burmese")
	}

	var failed int
	for _, v := range videos {
		fmt.Fprintf(os.Stderr, "\n%s\n", v)
		res, err := eng.Run(ctx, v, opts, printProgress)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			failed++
			if res != nil && res.LogPath != "" {
				fmt.Fprintf(os.Stderr, "  log: %s\n", res.LogPath)
			}
			fmt.Fprintf(os.Stderr, "FAILED %s: %v\n", v, err)
			continue
		}
		printSummary(res.Result, res.EngineID, res.LoadTime, res.WorkDir)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d videos failed", failed, len(videos))
	}
	return nil
}

// explainMissing turns the engine's list of missing models and tools into what to do next.
func explainMissing(err error, f runFlags) error {
	var miss *engine.MissingError
	if !errors.As(err, &miss) {
		return err
	}
	var lines []string
	if len(miss.Models) > 0 {
		var ids []string
		for _, m := range miss.Models {
			ids = append(ids, m.ID)
		}
		pull := "subgen models pull --asr " + f.asr + " --mt none"
		if f.engine == engine.Local {
			pull = "subgen models pull --asr " + f.asr + " --mt " + f.mt
		}
		lines = append(lines, fmt.Sprintf("model(s) %s missing; run: %s", strings.Join(ids, ", "), pull))
	}
	for _, t := range miss.Tools {
		if t == f.claudeBin {
			lines = append(lines, fmt.Sprintf("Claude Code CLI %q not found: install Claude Code and sign in, or pass --claude PATH", t))
		} else {
			lines = append(lines, fmt.Sprintf("%s not found", t))
		}
	}
	return errors.New(strings.Join(lines, "\n  "))
}

func parseRunFlags(man *models.Manifest, args []string) (runFlags, []string, error) {
	var f runFlags
	modelsDir, err := appdirs.ModelsDir()
	if err != nil {
		return f, nil, err
	}
	jobsDir, err := appdirs.JobsDir()
	if err != nil {
		return f, nil, err
	}
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	fs.StringVar(&f.engine, "engine", engine.Local, "translation engine: local (offline Hy-MT3) or claude (online, uses your Claude Code login)")
	fs.StringVar(&f.lang, "lang", engine.Languages[0].Code, "the videos' language: "+languageList())
	fs.StringVar(&f.asr, "asr", man.Default(models.RoleASR).ID, "speech recognition model id: the default is fast, whisper-large-v3-q5_0 is slower and more accurate (see: subgen models list)")
	fs.StringVar(&f.mt, "mt", man.Default(models.RoleMT).ID, "local translation model id (see: subgen models list)")
	fs.StringVar(&f.claudeModel, "claude-model", engine.DefaultClaudeModel, "Claude model for --engine claude: alias (sonnet, opus) or full name")
	fs.StringVar(&f.claudeBin, "claude", "claude", "Claude Code CLI binary")
	fs.StringVar(&f.style, "style", "", "offline translation style: spoken (default) or written, or your own description (Claude always uses spoken)")
	fs.StringVar(&f.modelsDir, "models-dir", modelsDir, "model folder")
	fs.StringVar(&f.workDir, "work-dir", jobsDir, "job cache folder")
	fs.StringVar(&f.outDir, "out-dir", "", "write SRT files here instead of next to the video")
	fs.StringVar(&f.ffmpeg, "ffmpeg", "ffmpeg", "ffmpeg binary")
	fs.StringVar(&f.whisperCLI, "whisper-cli", "whisper-cli", "whisper.cpp CLI binary")
	fs.StringVar(&f.llamaServer, "llama-server", "llama-server", "llama.cpp server binary")
	fs.IntVar(&f.parallel, "np", 0, "requests in flight (default: 8 local, 3 claude)")
	fs.IntVar(&f.batch, "batch", pipeline.DefaultBatchSize, "subtitle lines per Claude request")
	fs.IntVar(&f.threads, "threads", min(runtime.NumCPU(), 8), "whisper CPU threads")
	fs.BoolVar(&f.noGPU, "no-gpu", false, "run Whisper and the local model on CPU only")
	fs.BoolVar(&f.bom, "bom", false, "write a UTF-8 BOM in the SRT files")
	fs.BoolVar(&f.fresh, "fresh", false, "ignore cached audio, segments and translations")
	fs.BoolVar(&f.keepAudio, "keep-audio", false, "keep the extracted WAV in the job folder")
	if err := fs.Parse(args); err != nil {
		return f, nil, err
	}
	videos := fs.Args()
	if len(videos) == 0 {
		return f, nil, errors.New("usage: subgen run [flags] VIDEO...")
	}
	for _, v := range videos {
		if fi, err := os.Stat(v); err != nil || !fi.Mode().IsRegular() {
			return f, nil, fmt.Errorf("not a file: %s", v)
		}
	}
	return f, videos, nil
}

// languageList names the video languages for the --lang help: "en (English), zh (…)".
func languageList() string {
	var out []string
	for _, l := range engine.Languages {
		out = append(out, l.Code+" ("+l.Name+")")
	}
	return strings.Join(out, ", ")
}

func printProgress(p pipeline.Progress) {
	eta := "--:--"
	if p.ETA > 0 {
		eta = clock(p.ETA)
	}
	fmt.Fprintf(os.Stderr, "\r  [%-13s %3.0f%%]  overall %3.0f%%  elapsed %s  eta %s  %-20s",
		p.Stage, 100*p.StageFraction, 100*p.Overall, clock(p.Elapsed), eta, p.Detail)
}

func printSummary(res *pipeline.Result, engineID string, loadTime time.Duration, workDir string) {
	fmt.Printf("  media %s, %d words → %d sentences (%d translated now) → %d cues, engine=%s\n",
		clock(res.MediaDuration), res.Words, res.Sentences, res.Translated, res.Cues, engineID)
	var work time.Duration
	allFresh := true
	for s := pipeline.StageExtract; s <= pipeline.StageWrite; s++ {
		note := ""
		if res.Cached[s] {
			note = "  (cached)"
			allFresh = false
		}
		work += res.Timings[s]
		fmt.Printf("    %-14s %8s%s\n", s, res.Timings[s].Round(100*time.Millisecond), note)
	}
	fmt.Printf("    %-14s %8s\n", "total", res.Total.Round(100*time.Millisecond))
	if loadTime > 0 {
		fmt.Printf("    %-14s %8s  (part of translate)\n", "model load", loadTime.Round(100*time.Millisecond))
	}
	if res.MediaDuration > 0 {
		rtf := work.Seconds() / res.MediaDuration.Seconds()
		proj := time.Duration(rtf * float64(time.Hour))
		qual := ""
		if !allFresh {
			qual = "  (some stages cached: rerun with --fresh for a full benchmark)"
		}
		fmt.Printf("    real-time factor %.2f → 1-hour video ≈ %s%s\n", rtf, clock(proj), qual)
	}
	fmt.Printf("  → %s\n  → %s\n  job folder: %s\n", res.SourceSRT, res.BurmeseSRT, workDir)
}

func clock(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
