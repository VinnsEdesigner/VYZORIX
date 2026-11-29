package ssr

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ErrNoBuild is returned when no renderable build exists and building is disabled.
var ErrNoBuild = errors.New("no SSR build available")

// Builder produces the console's server-renderable build.
//
// It runs the workspace's own build (pnpm in the console package) rather than assembling
// one itself: the app owns its bundler config, and duplicating that here is how the build
// and the app drift apart.
type Builder struct {
	log  *slog.Logger
	cfg  Config
	root string
	// run executes the build; a field so a test can substitute it without pnpm.
	run func(ctx context.Context, dir string) error
}

// NewBuilder builds a Builder rooted at root (the repository root).
func NewBuilder(cfg Config, log *slog.Logger, root string) *Builder {
	if log == nil {
		log = slog.Default()
	}

	return &Builder{cfg: cfg, log: log, root: root, run: runPnpmBuild}
}

// ServerEntry is the file the proxy imports to render. Its presence, together with its
// sibling assets directory, is what "a build exists" means.
func (b *Builder) ServerEntry() string {
	return filepath.Join(b.webDir(), "dist", "server", "server.js")
}

func (b *Builder) webDir() string {
	if filepath.IsAbs(b.cfg.WebDir) {
		return b.cfg.WebDir
	}

	return filepath.Join(b.root, b.cfg.WebDir)
}

// NeedsBuild reports whether a renderable build is missing or incomplete.
//
// The entry file alone is not enough: a build interrupted between writing server.js and
// its assets leaves an entry that imports files which are not there, which is exactly the
// failure this check exists to catch.
func (b *Builder) NeedsBuild() bool {
	entry := b.ServerEntry()
	if info, err := os.Stat(entry); err != nil || info.IsDir() {
		return true
	}

	assets := filepath.Join(filepath.Dir(entry), "assets")
	entries, err := os.ReadDir(assets)
	if err != nil {
		return true
	}

	return len(entries) == 0
}

// EnsureBuilt builds when a renderable output is missing and building is allowed.
//
// It returns built=true when it ran the build, so the caller knows to reload. When
// building is disabled and nothing exists it returns ErrNoBuild, which the proxy turns
// into "serve static files only" rather than a failed boot.
func (b *Builder) EnsureBuilt(ctx context.Context) (built bool, err error) {
	if !b.NeedsBuild() {
		return false, nil
	}
	if !b.cfg.AutoBuild {
		return false, ErrNoBuild
	}

	if err := b.Build(ctx); err != nil {
		return false, err
	}

	return true, nil
}

// Build runs the console's build with a bounded timeout.
func (b *Builder) Build(ctx context.Context) error {
	timeout := time.Duration(b.cfg.BuildTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dir := b.webDir()
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("ssr: web dir %q does not exist", dir)
	}

	b.log.Info("ssr: building the console", "dir", dir, "timeout", timeout)

	if err := b.run(ctx, dir); err != nil {
		return fmt.Errorf("ssr: build failed: %w", err)
	}

	if b.NeedsBuild() {
		return fmt.Errorf("ssr: build finished but %q is still missing", b.ServerEntry())
	}

	b.log.Info("ssr: console built", "entry", b.ServerEntry())

	return nil
}

// runPnpmBuild is the default build command: the package's own `build` script.
//
// Output is folded into the error rather than streamed, so a failed build carries its
// compiler output to whoever asked for it.
func runPnpmBuild(ctx context.Context, dir string) error {
	cmd := exec.CommandContext(ctx, "pnpm", "run", "build")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CI=1")

	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}

	return nil
}
