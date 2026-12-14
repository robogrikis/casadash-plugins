// Command dist builds every plugin in plugins/ into dist/:
//
//	dist/<id>/manifest.json   with code.sha256 filled in (code plugins)
//	dist/<id>/README.md
//	dist/<id>/<id>.wasm       code plugins only
//	dist/<id>/ui.html         if the plugin has one, with sdk/ui/casadash.js inlined
//	dist/catalog.json         list of all plugins, for CasaDash
//
// Each plugin has a kind, written to the catalog:
//
//	light      a manifest only, no code
//	sandboxed  Go compiled to WebAssembly, run in CasaDash's sandbox
//	native     a Go package (plugins/<id>) that CasaDash 0.8+ compiles in,
//	           with its WebAssembly entry point in plugins/<id>/wasm for
//	           older CasaDash versions
//
// Plugins that search the local network ("permissions": {"lan": true}) only
// run compiled into CasaDash, so they are skipped here.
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

	"github.com/robogrikis/casadash-plugins/sdk/ui"
	"sort"
)

type entry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Icon        string `json:"icon,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	Kind        string `json:"kind"`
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
		// LAN access is only for plugins compiled into CasaDash: there is
		// nothing to build or publish (CasaDash lists them by itself).
		if perm, _ := m["permissions"].(map[string]any); perm["lan"] == true {
			fmt.Printf("%-16s native only (searches the LAN): not published\n", id)
			continue
		}
		target := filepath.Join(out, id)
		if err := os.MkdirAll(target, 0o755); err != nil {
			return err
		}
		kind, size, sum := "light", 0, ""
		if _, hasCode := m["code"]; hasCode {
			code, ok := m["code"].(map[string]any)
			if !ok || code["wasm"] != id+".wasm" {
				return fmt.Errorf("%s: code.wasm must be %q", mf, id+".wasm")
			}
			kind = "sandboxed"
			src := dir
			if st, err := os.Stat(filepath.Join(dir, "wasm")); err == nil && st.IsDir() {
				src, kind = filepath.Join(dir, "wasm"), "native"
			}
			wasm := filepath.Join(target, id+".wasm")
			cmd := exec.Command("go", "build", "-trimpath", "-buildmode=c-shared", "-ldflags=-s -w", "-o", wasm, "./"+filepath.ToSlash(src))
			cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("building %s: %w", id, err)
			}
			wb, err := os.ReadFile(wasm)
			if err != nil {
				return err
			}
			h := sha256.Sum256(wb)
			sum, size = hex.EncodeToString(h[:]), len(wb)
			code["sha256"] = sum
		} else if _, ok := m["fetch"].(map[string]any); !ok {
			return fmt.Errorf("%s: a plugin needs fetch (Light) or code", mf)
		}
		mb, _ := json.MarshalIndent(m, "", "  ")
		if err := os.WriteFile(filepath.Join(target, "manifest.json"), append(mb, '\n'), 0o644); err != nil {
			return err
		}
		if ui, ok := m["ui"].(string); ok && ui != "" {
			if err := copyUI(filepath.Join(dir, ui), filepath.Join(target, ui)); err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
		}
		if rb, err := os.ReadFile(filepath.Join(dir, "README.md")); err == nil {
			if err := os.WriteFile(filepath.Join(target, "README.md"), rb, 0o644); err != nil {
				return err
			}
		}
		str := func(k string) string { s, _ := m[k].(string); return s }
		catalog = append(catalog, entry{ID: id, Name: str("name"), Version: str("version"), Description: str("description"), Icon: str("icon"), Homepage: str("homepage"), Kind: kind, Manifest: id + "/manifest.json"})
		fmt.Printf("%-16s %-9s %6d KB %s\n", id, kind, size/1024, sum)
	}
	cb, _ := json.MarshalIndent(map[string]any{"api": 1, "name": "casadash-plugins", "plugins": catalog}, "", "  ")
	return os.WriteFile(filepath.Join(out, "catalog.json"), append(cb, '\n'), 0o644)
}

// copyUI copies a plugin's ui.html. The UI runs with a CSP that blocks
// loading files, so <script src="casadash.js"></script> is replaced by the
// helper's source inline (see sdk/ui).
func copyUI(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	b = ui.Inline(b)
	if len(b) > 512<<10 {
		return fmt.Errorf("%s is larger than 512 KB", src)
	}
	return os.WriteFile(dst, b, 0o644)
}
