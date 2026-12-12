// Package project associates a working directory with the project that contains it.
//
// Association is based only on the filesystem: the nearest ancestor directory
// containing a project marker. Process names are never used.
package project

import (
	"os"
	"path/filepath"
)

// Markers are files or directories whose presence marks a project root.
var Markers = []string{
	".git",
	"go.mod",
	"package.json",
	"Cargo.toml",
	"pyproject.toml",
	"Gemfile",
	"composer.json",
	"pom.xml",
	"build.gradle",
	"build.gradle.kts",
	"mix.exs",
	"deno.json",
}

// Project is a directory identified as a project root.
type Project struct {
	Name   string // base name of Root
	Root   string
	Marker string // the marker that identified Root
}

// Resolver detects projects and caches results per directory, since many
// processes share a working directory. It is not safe for concurrent use.
type Resolver struct {
	cache map[string]*Project
	home  string
}

// NewResolver returns a Resolver. The user's home directory and the
// filesystem root are never reported as projects, even if they contain a marker.
func NewResolver() *Resolver {
	home, _ := os.UserHomeDir() // without a home directory there is simply nothing to exclude
	return &Resolver{cache: make(map[string]*Project), home: home}
}

// Detect returns the project containing dir, or nil if none was found.
func (r *Resolver) Detect(dir string) *Project {
	if dir == "" || !filepath.IsAbs(dir) {
		return nil
	}
	dir = filepath.Clean(dir)
	if p, ok := r.cache[dir]; ok {
		return p
	}
	var found *Project
	for d := dir; ; d = filepath.Dir(d) {
		if d == r.home || d == filepath.Dir(d) {
			break
		}
		if m := marker(d); m != "" {
			found = &Project{Name: filepath.Base(d), Root: d, Marker: m}
			break
		}
	}
	r.cache[dir] = found
	return found
}

func marker(dir string) string {
	for _, m := range Markers {
		if _, err := os.Lstat(filepath.Join(dir, m)); err == nil {
			return m
		}
	}
	return ""
}
