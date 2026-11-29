// Command vyzorix-ssr ensures the console has a renderable SSR build.
//
// It is the one job the Go side owns for SSR: the render itself is JavaScript
// (a TanStack Start fetch handler) and runs in-process in the Node proxy. The
// proxy runs this binary at boot, and again when a render fails with a module
// error, so a stale or missing build is repaired without a human.
//
// It prints a single JSON object on stdout describing what it found and did, so
// the proxy can decide whether it must reload the handler.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/VinnsEdesigner/vyzorix/apps/proxy-server/ssr"
)

type result struct {
	OK      bool   `json:"ok"`
	Built   bool   `json:"built"`
	Entry   string `json:"entry"`
	Message string `json:"message,omitempty"`
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg := ssr.LoadConfig()
	if !cfg.Enabled {
		writeJSON(result{OK: false, Message: "ssr disabled"})

		return
	}

	root, err := repoRoot()
	if err != nil {
		writeJSON(result{OK: false, Message: err.Error()})

		return
	}

	builder := ssr.NewBuilder(cfg, log, root)
	built, err := builder.EnsureBuilt(context.Background())
	if err != nil {
		writeJSON(result{OK: false, Built: built, Entry: builder.ServerEntry(), Message: err.Error()})

		return
	}

	writeJSON(result{OK: true, Built: built, Entry: builder.ServerEntry()})
}

// repoRoot walks up from the working directory to the module root, so the
// command works whether it is run from the repository or from proxy/.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		if _, statErr := os.Stat(filepath.Join(dir, "pnpm-workspace.yaml")); statErr == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("ssr: could not find the repository root (no pnpm-workspace.yaml above %q)", dir)
		}

		dir = parent
	}
}

func writeJSON(r result) {
	_ = json.NewEncoder(os.Stdout).Encode(r)
}
