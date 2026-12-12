package project

import (
	"os"
	"path/filepath"
	"testing"
)

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func touch(t *testing.T, parts ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(parts...), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetect(t *testing.T) {
	base := t.TempDir()
	backend := mkdir(t, base, "backend")
	touch(t, backend, "package.json")
	mkdir(t, backend, "src", "routes")

	mono := mkdir(t, base, "mono")
	mkdir(t, mono, ".git")
	web := mkdir(t, mono, "apps", "web")
	touch(t, web, "package.json")

	plain := mkdir(t, base, "plain", "dir")

	r := NewResolver()
	tests := []struct {
		dir      string
		wantRoot string
	}{
		{filepath.Join(backend, "src", "routes"), backend},
		{backend, backend},
		{web, web},                          // nearest marker wins
		{filepath.Join(mono, "apps"), mono}, // falls back to the .git root
		{plain, ""},                         // no marker anywhere
		{"", ""},                            // unavailable working directory
		{"relative/path", ""},               // not an observed absolute path
	}
	for _, tt := range tests {
		got := r.Detect(tt.dir)
		switch {
		case tt.wantRoot == "" && got != nil:
			t.Errorf("Detect(%q) = %+v, want nil", tt.dir, got)
		case tt.wantRoot != "" && (got == nil || got.Root != tt.wantRoot):
			t.Errorf("Detect(%q) = %+v, want root %q", tt.dir, got, tt.wantRoot)
		case got != nil && got.Name != filepath.Base(tt.wantRoot):
			t.Errorf("Detect(%q).Name = %q", tt.dir, got.Name)
		}
	}
}

func TestDetectNeverReportsHome(t *testing.T) {
	home := t.TempDir()
	touch(t, home, "package.json") // e.g. a stray ~/package.json
	sub := mkdir(t, home, "notes")
	r := &Resolver{cache: map[string]*Project{}, home: home}
	if got := r.Detect(sub); got != nil {
		t.Errorf("Detect = %+v, want nil (home directory is not a project)", got)
	}
}
