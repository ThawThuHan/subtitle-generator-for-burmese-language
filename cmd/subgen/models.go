package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ThawThuHan/thawburmesesub-engine/models"

	"thaw-burmese-subtitle/internal/appdirs"
)

func modelsCmd(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: subgen models list|pull")
	}
	man, err := models.Load()
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("models "+args[0], flag.ExitOnError)
	defDir, err := appdirs.ModelsDir()
	if err != nil {
		return err
	}
	dir := fs.String("models-dir", defDir, "model folder")
	asr := fs.String("asr", man.Default(models.RoleASR).ID, "speech recognition model id(s), comma separated, or \"all\"")
	mt := fs.String("mt", man.Default(models.RoleMT).ID, "local translation model id(s), comma separated, \"all\", or \"none\" (online translation only); with any, the name list model too")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	switch args[0] {
	case "list":
		fmt.Println("models dir:", *dir)
		for _, m := range man.Models {
			state := "missing"
			if models.Installed(*dir, m) {
				state = "ok"
			}
			def := ""
			if m.Default {
				def = " (default)"
			}
			fmt.Printf("  %-8s %-5s %-30s %9s  %s%s\n", state, m.Role, m.ID, humanBytes(m.Size), m.License, def)
		}
		return nil

	case "pull":
		asrs, err := selectModels(man, models.RoleASR, *asr)
		if err != nil {
			return err
		}
		if len(asrs) == 0 {
			return errors.New("--asr: at least one speech recognition model is needed")
		}
		mts, err := selectModels(man, models.RoleMT, *mt)
		if err != nil {
			return err
		}
		want := append([]models.Model{man.Default(models.RoleVAD)}, asrs...)
		want = append(want, mts...)
		if len(mts) > 0 { // offline translation needs the name list model too
			want = append(want, man.Default(models.RoleNames))
		}
		for _, m := range want {
			if err := pull(ctx, *dir, m); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("unknown models command %q", args[0])
}

// selectModels picks models of one role: comma separated ids, "all", or "none".
func selectModels(man *models.Manifest, role models.Role, spec string) ([]models.Model, error) {
	switch spec {
	case "all":
		return man.ByRole(role), nil
	case "none": // e.g. online translation only
		return nil, nil
	}
	var out []models.Model
	for id := range strings.SplitSeq(spec, ",") {
		m, ok := man.Get(strings.TrimSpace(id))
		if !ok || m.Role != role {
			return nil, fmt.Errorf("unknown %s model %q (see: subgen models list)", role, id)
		}
		out = append(out, m)
	}
	return out, nil
}

func pull(ctx context.Context, dir string, m models.Model) error {
	start := time.Now()
	var last time.Time
	err := models.Download(ctx, &http.Client{}, dir, m, func(done, total int64) {
		if now := time.Now(); now.Sub(last) >= time.Second || done == total {
			last = now
			rate := float64(done) / max(time.Since(start).Seconds(), 0.001)
			fmt.Fprintf(os.Stderr, "\r%-30s %5.1f%%  %9s / %9s  %7s/s", m.ID,
				100*float64(done)/float64(total), humanBytes(done), humanBytes(total), humanBytes(int64(rate)))
		}
	})
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s ok (%s)\n", m.ID, time.Since(start).Round(time.Second))
	return nil
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
