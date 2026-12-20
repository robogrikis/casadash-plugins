package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func light(id, version, extra string) string {
	return `{"api":1,"id":"` + id + `","name":"` + id + `","version":"` + version + `"` + extra +
		`,"fetch":{"url":"{{url}}","format":"feed"},"widget":{"type":"list","items":"items"}}`
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildMinCasaDash(t *testing.T) {
	src, out := t.TempDir(), filepath.Join(t.TempDir(), "dist")
	write(t, filepath.Join(src, "plain", "manifest.json"), light("plain", "1.0.0", ""))
	write(t, filepath.Join(src, "plain", "README.md"), "plain")
	// rss: 1.1.0 needs CasaDash 0.20, 1.0.0 stays for older ones
	write(t, filepath.Join(src, "rss", "manifest.json"), light("rss", "1.1.0", `,"minCasaDash":"0.20.0","description":"new"`))
	write(t, filepath.Join(src, "rss", "README.md"), "new readme")
	write(t, filepath.Join(src, "rss", "older", "1.0.0", "manifest.json"), light("rss", "1.0.0", `,"description":"old"`))
	write(t, filepath.Join(src, "rss", "older", "1.0.0", "README.md"), "old readme")
	// fresh: nothing for older CasaDash
	write(t, filepath.Join(src, "fresh", "manifest.json"), light("fresh", "1.0.0", `,"minCasaDash":"0.20.0"`))
	if err := build(src, out); err != nil {
		t.Fatal(err)
	}
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(out, p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var doc struct {
		Plugins      []entry `json:"plugins"`
		NewerPlugins []entry `json:"newerPlugins"`
	}
	if err := json.Unmarshal([]byte(read("catalog.json")), &doc); err != nil {
		t.Fatal(err)
	}
	byID := map[string]entry{}
	for _, e := range doc.Plugins {
		byID[e.ID] = e
	}
	if p := byID["plain"]; p.Version != "1.0.0" || p.Manifest != "plain/manifest.json" || p.Releases != nil || p.MinCasaDash != "" {
		t.Errorf("plain: %+v", p)
	}
	// what CasaDash 0.19 reads: the version without minCasaDash, at the old path
	r := byID["rss"]
	if r.Version != "1.0.0" || r.Manifest != "rss/manifest.json" || r.Description != "old" || r.MinCasaDash != "" || len(r.Releases) != 2 ||
		r.Releases[0] != (release{Version: "1.1.0", Manifest: "rss/1.1.0/manifest.json", Kind: "light", MinCasaDash: "0.20.0", Description: "new"}) ||
		r.Releases[1] != (release{Version: "1.0.0", Manifest: "rss/1.0.0/manifest.json", Kind: "light"}) {
		t.Errorf("rss: %+v", r)
	}
	if m := read("rss/manifest.json"); strings.Contains(m, "minCasaDash") || !strings.Contains(m, `"1.0.0"`) || read("rss/README.md") != "old readme" {
		t.Errorf("rss/manifest.json is not the version for older CasaDash: %s", m)
	}
	if m := read("rss/1.1.0/manifest.json"); !strings.Contains(m, `"minCasaDash": "0.20.0"`) || read("rss/1.1.0/README.md") != "new readme" {
		t.Errorf("rss 1.1.0: %s", m)
	}
	// no manifest older CasaDash can't read is reachable from "plugins"
	for _, e := range doc.Plugins {
		if strings.Contains(read(e.Manifest), "minCasaDash") {
			t.Errorf("%s: plugins points at a manifest with minCasaDash", e.ID)
		}
	}
	if _, listed := byID["fresh"]; listed || len(doc.NewerPlugins) != 1 || doc.NewerPlugins[0].ID != "fresh" ||
		doc.NewerPlugins[0].MinCasaDash != "0.20.0" || doc.NewerPlugins[0].Manifest != "fresh/1.0.0/manifest.json" {
		t.Errorf("fresh: %+v %+v", byID["fresh"], doc.NewerPlugins)
	}
}

func TestBuildRefusesBadVersions(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"bad minCasaDash":  {"x/manifest.json": light("x", "1.0.0", `,"minCasaDash":"v0.20"`)},
		"older not older":  {"x/manifest.json": light("x", "1.0.0", ""), "x/older/1.0.0/manifest.json": light("x", "1.0.0", "")},
		"folder ≠ version": {"x/manifest.json": light("x", "2.0.0", ""), "x/older/1.0/manifest.json": light("x", "1.0.0", "")},
		"older with code": {"x/manifest.json": light("x", "2.0.0", ""),
			"x/older/1.0.0/manifest.json": `{"api":1,"id":"x","name":"x","version":"1.0.0","code":{"wasm":"x.wasm"}}`},
	} {
		src := t.TempDir()
		for p, s := range files {
			write(t, filepath.Join(src, p), s)
		}
		if err := build(src, filepath.Join(t.TempDir(), "dist")); err == nil {
			t.Errorf("%s: built", name)
		}
	}
}
