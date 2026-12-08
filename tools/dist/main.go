// Command dist builds every plugin in plugins/ into dist/:
//
//	dist/<id>/manifest.json   with code.sha256 filled in
//	dist/<id>/README.md
//	dist/<id>/<id>.wasm
//	dist/catalog.json         list of all plugins, for CasaDash
//
// Run it from the repository root: go run ./tools/dist
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

type entry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Icon        string `json:"icon,omitempty"`
	Manifest    string `json:"manifest"` // relative to catalog.json
}

func main() {
	if err := build("plugins", "dist"); err != nil {
		fmt.Fprintln(os.Stderr, "dist:", err)
		os.Exit(1)
	}
}

func build(src, out string) error {
	dirs, err := filepath.Glob(filepath.Join(src, "*", "manifest.json"))
	if err != nil {
		return err
	}
	sort.Strings(dirs)
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	var catalog []entry
	for _, mf := range dirs {
		dir := filepath.Dir(mf)
		id := filepath.Base(dir)
		var m map[string]any
		b, err := os.ReadFile(mf)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return fmt.Errorf("%s: %w", mf, err)
		}
		if m["id"] != id {
			return fmt.Errorf("%s: id must be %q (the folder name)", mf, id)
		}
		code, ok := m["code"].(map[string]any)
		if !ok || code["wasm"] != id+".wasm" {
			return fmt.Errorf("%s: code.wasm must be %q", mf, id+".wasm")
		}
		target := filepath.Join(out, id)
		if err := os.MkdirAll(target, 0o755); err != nil {
			return err
		}
		wasm := filepath.Join(target, id+".wasm")
		cmd := exec.Command("go", "build", "-trimpath", "-buildmode=c-shared", "-ldflags=-s -w", "-o", wasm, "./"+filepath.ToSlash(dir))
		cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("building %s: %w", id, err)
		}
		wb, err := os.ReadFile(wasm)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(wb)
		code["sha256"] = hex.EncodeToString(sum[:])
		mb, _ := json.MarshalIndent(m, "", "  ")
		if err := os.WriteFile(filepath.Join(target, "manifest.json"), append(mb, '\n'), 0o644); err != nil {
			return err
		}
		if rb, err := os.ReadFile(filepath.Join(dir, "README.md")); err == nil {
			if err := os.WriteFile(filepath.Join(target, "README.md"), rb, 0o644); err != nil {
				return err
			}
		}
		str := func(k string) string { s, _ := m[k].(string); return s }
		catalog = append(catalog, entry{ID: id, Name: str("name"), Version: str("version"), Description: str("description"), Icon: str("icon"), Manifest: id + "/manifest.json"})
		fmt.Printf("%-12s %s  %6d KB\n", id, code["sha256"], len(wb)/1024)
	}
	cb, _ := json.MarshalIndent(map[string]any{"api": 1, "plugins": catalog}, "", "  ")
	return os.WriteFile(filepath.Join(out, "catalog.json"), append(cb, '\n'), 0o644)
}
