package ssr

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func newTestBuilder(t *testing.T, autoBuild bool, run func(context.Context, string) error) *Builder {
	t.Helper()

	root := t.TempDir()
	web := filepath.Join(root, "apps", "web")
	if err := os.MkdirAll(web, 0o755); err != nil {
		t.Fatalf("mkdir web: %v", err)
	}

	b := NewBuilder(Config{WebDir: "apps/web", AutoBuild: autoBuild, BuildTimeoutSeconds: 5}, slog.Default(), root)
	b.run = run

	return b
}

func writeBuild(t *testing.T, b *Builder, withAssets bool) {
	t.Helper()

	serverDir := filepath.Dir(b.ServerEntry())
	if err := os.MkdirAll(serverDir, 0o755); err != nil {
		t.Fatalf("mkdir server: %v", err)
	}
	if err := os.WriteFile(b.ServerEntry(), []byte("export default {}"), 0o644); err != nil {
		t.Fatalf("write entry: %v", err)
	}

	if withAssets {
		assets := filepath.Join(serverDir, "assets")
		if err := os.MkdirAll(assets, 0o755); err != nil {
			t.Fatalf("mkdir assets: %v", err)
		}
		if err := os.WriteFile(filepath.Join(assets, "chunk.js"), []byte("x"), 0o644); err != nil {
			t.Fatalf("write asset: %v", err)
		}
	}
}

// A complete build needs nothing: the builder must not run pnpm.
func TestNeedsBuildIsFalseForACompleteBuild(t *testing.T) {
	b := newTestBuilder(t, true, func(context.Context, string) error {
		t.Fatal("build ran for a complete build")

		return nil
	})
	writeBuild(t, b, true)

	if b.NeedsBuild() {
		t.Fatal("NeedsBuild = true for a complete build")
	}

	built, err := b.EnsureBuilt(context.Background())
	if err != nil || built {
		t.Fatalf("EnsureBuilt = (%v, %v), want (false, nil)", built, err)
	}
}

// An entry without its assets is the interrupted-build case: the entry imports chunks
// that are not there, so it must count as needing a build.
func TestNeedsBuildIsTrueWhenAssetsAreMissing(t *testing.T) {
	b := newTestBuilder(t, true, func(context.Context, string) error { return nil })
	writeBuild(t, b, false)

	if !b.NeedsBuild() {
		t.Fatal("NeedsBuild = false for an entry with no assets")
	}
}

// A missing build is produced automatically, and the caller learns it was built.
func TestEnsureBuiltBuildsWhenMissing(t *testing.T) {
	ran := false
	var b *Builder
	b = newTestBuilder(t, true, func(_ context.Context, dir string) error {
		ran = true
		if dir == "" {
			t.Error("build ran with an empty dir")
		}
		writeBuild(t, b, true)

		return nil
	})

	built, err := b.EnsureBuilt(context.Background())
	if err != nil {
		t.Fatalf("EnsureBuilt: %v", err)
	}
	if !ran || !built {
		t.Fatalf("ran=%v built=%v, want both true", ran, built)
	}
}

// With auto-build off and nothing present, it reports ErrNoBuild rather than running
// pnpm, so a pipeline-built deployment is left alone.
func TestEnsureBuiltRefusesWhenAutoBuildIsOff(t *testing.T) {
	b := newTestBuilder(t, false, func(context.Context, string) error {
		t.Fatal("build ran with auto-build off")

		return nil
	})

	if _, err := b.EnsureBuilt(context.Background()); !errors.Is(err, ErrNoBuild) {
		t.Fatalf("err = %v, want ErrNoBuild", err)
	}
}

// A build that reports success but leaves no entry is a failure, not a pass.
func TestBuildFailsWhenTheEntryIsStillMissing(t *testing.T) {
	b := newTestBuilder(t, true, func(context.Context, string) error { return nil })

	if err := b.Build(context.Background()); err == nil {
		t.Fatal("Build succeeded with no output")
	}
}
