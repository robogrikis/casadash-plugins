// Command dist builds every plugin in plugins/ into dist/:
//
//	dist/<id>/manifest.json   with code.sha256 filled in (code plugins)
//	dist/<id>/README.md
//	dist/<id>/<id>.wasm       code plugins only
//	dist/<id>/ui.html         if the plugin has one, with sdk/ui/casadash.js inlined
//	dist/catalog.json         list of all plugins, for CasaDash
//
// A plugin version that needs a newer CasaDash says so with "minCasaDash"
// in its manifest. CasaDash 0.19 and older refuse such manifests (they
// don't know the field), so they must keep getting a version without it:
//
//	plugins/<id>/                    the newest version
//	plugins/<id>/older/<version>/    earlier versions older CasaDash still
//	                                 needs (Light only: manifest.json, and
//	                                 README.md if it differs)
//
// For such plugins every version is also published at
// dist/<id>/<version>/, dist/<id>/ holds the newest version without a
// minCasaDash (where installed plugins and install links point), and the
// catalog entry lists all of them under "releases". A plugin with no
// version for older CasaDash goes under "newerPlugins", which CasaDash 0.19
// and older don't read. See "Minimum CasaDash version" in CasaDash's
// docs/plugins.md.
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
	"regexp"
	"sort"
	"strconv"

	"github.com/robogrikis/casadash-plugins/sdk/ui"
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
	// only for plugins with versions that need a newer CasaDash
	MinCasaDash string    `json:"minCasaDash,omitempty"`
	Releases    []release `json:"releases,omitempty"`
}

type release struct {
	Version     string `json:"version"`
	Manifest    string `json:"manifest"`
	Kind        string `json:"kind"`
	MinCasaDash string `json:"minCasaDash,omitempty"`
	Description string `json:"description,omitempty"` // if it differs from the entry's
}

// version is one version of a plugin, ready to publish.
type version struct {
	dir string // source folder
	m   map[string]any
	v   [3]int
}

func (v version) str(k string) string { s, _ := v.m[k].(string); return s }

var (
	versionRe    = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)([-+][0-9A-Za-z.-]+)?$`)
	minVersionRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

func parseVersion(s string) ([3]int, bool) {
	var out [3]int
	p := versionRe.FindStringSubmatch(s)
	if p == nil {
		return out, false
	}
	for i := range out {
		out[i], _ = strconv.Atoi(p[i+1])
	}
	return out, true
}

func newer(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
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
	catalog, newerPlugins := []entry{}, []entry{}
	for _, mf := range dirs {
		dir := filepath.Dir(mf)
		id := filepath.Base(dir)
		cur, err := readVersion(dir, id)
		if err != nil {
			return err
		}
		// LAN access is only for plugins compiled into CasaDash: there is
		// nothing to build or publish (CasaDash lists them by itself).
		if perm, _ := cur.m["permissions"].(map[string]any); perm["lan"] == true {
			fmt.Printf("%-16s native only (searches the LAN): not published\n", id)
			continue
		}
		versions := []version{cur}
		older, _ := filepath.Glob(filepath.Join(dir, "older", "*", "manifest.json"))
		for _, omf := range older {
			v, err := readVersion(filepath.Dir(omf), id)
			if err != nil {
				return err
			}
			if filepath.Base(v.dir) != v.str("version") {
				return fmt.Errorf("%s: folder name must equal version %q", omf, v.str("version"))
			}
			if _, code := v.m["code"]; code {
				return fmt.Errorf("%s: older versions must be Light plugins (no code)", omf)
			}
			if !newer(cur.v, v.v) {
				return fmt.Errorf("%s: version %s is not older than %s", omf, v.str("version"), cur.str("version"))
			}
			versions = append(versions, v)
		}
		sort.Slice(versions, func(i, j int) bool { return newer(versions[i].v, versions[j].v) })
		for i := 1; i < len(versions); i++ {
			if versions[i].v == versions[i-1].v {
				return fmt.Errorf("%s: version %s is there twice", dir, versions[i].str("version"))
			}
		}
		// legacy: the newest version CasaDash 0.19 and older can read
		legacy := -1
		for i, v := range versions {
			if v.str("minCasaDash") == "" {
				legacy = i
				break
			}
		}
		target := filepath.Join(out, id)
		e := entry{ID: id, Name: cur.str("name"), Description: cur.str("description"), Icon: cur.str("icon"), Homepage: cur.str("homepage")}
		if len(versions) == 1 && legacy == 0 {
			// the usual case: one version for every CasaDash
			kind, size, sum, err := publish(cur, id, target)
			if err != nil {
				return err
			}
			e.Version, e.Kind, e.Manifest = cur.str("version"), kind, id+"/manifest.json"
			catalog = append(catalog, e)
			fmt.Printf("%-16s %-9s %6d KB %s\n", id, kind, size/1024, sum)
			continue
		}
		for i, v := range versions {
			vs := v.str("version")
			kind, size, sum, err := publish(v, id, filepath.Join(target, vs))
			if err != nil {
				return err
			}
			e.Releases = append(e.Releases, release{Version: vs, Manifest: id + "/" + vs + "/manifest.json", Kind: kind, MinCasaDash: v.str("minCasaDash"),
				Description: v.str("description")})
			note := ""
			if m := v.str("minCasaDash"); m != "" {
				note = " needs CasaDash " + m
			}
			if i == legacy {
				// where CasaDash 0.19 and older, installed plugins and
				// install links find it
				if _, _, _, err := publish(v, id, target); err != nil {
					return err
				}
				// older CasaDash shows the entry: describe what it installs
				e.Version, e.Kind, e.Manifest = vs, kind, id+"/manifest.json"
				e.Name, e.Description, e.Icon = v.str("name"), v.str("description"), v.str("icon")
				note += " (for older CasaDash)"
			}
			fmt.Printf("%-16s %-9s %6d KB %s %s%s\n", id, kind, size/1024, sum, vs, note)
		}
		for i := range e.Releases {
			if e.Releases[i].Description == e.Description {
				e.Releases[i].Description = ""
			}
		}
		if legacy >= 0 {
			catalog = append(catalog, e)
			continue
		}
		// no version for CasaDash before 0.20: only newer ones list it
		r := e.Releases[0]
		e.Version, e.Kind, e.Manifest, e.MinCasaDash = r.Version, r.Kind, r.Manifest, r.MinCasaDash
		newerPlugins = append(newerPlugins, e)
		fmt.Printf("%-16s only for CasaDash %s and newer: hidden from older versions\n", id, r.MinCasaDash)
	}
	doc := map[string]any{"api": 1, "name": "casadash-plugins", "plugins": catalog}
	if len(newerPlugins) > 0 {
		doc["newerPlugins"] = newerPlugins
	}
	cb, _ := json.MarshalIndent(doc, "", "  ")
	return os.WriteFile(filepath.Join(out, "catalog.json"), append(cb, '\n'), 0o644)
}

// readVersion reads and checks the manifest in dir.
func readVersion(dir, id string) (version, error) {
	mf := filepath.Join(dir, "manifest.json")
	b, err := os.ReadFile(mf)
	if err != nil {
		return version{}, err
	}
	v := version{dir: dir}
	if err := json.Unmarshal(b, &v.m); err != nil {
		return version{}, fmt.Errorf("%s: %w", mf, err)
	}
	if v.m["id"] != id {
		return version{}, fmt.Errorf("%s: id must be %q (the folder name)", mf, id)
	}
	var ok bool
	if v.v, ok = parseVersion(v.str("version")); !ok {
		return version{}, fmt.Errorf("%s: version must look like 1.2.3", mf)
	}
	if m, has := v.m["minCasaDash"]; has {
		if s, _ := m.(string); !minVersionRe.MatchString(s) {
			return version{}, fmt.Errorf("%s: minCasaDash must look like 0.20.0", mf)
		}
	}
	return v, nil
}

// publish writes one version of a plugin into target: manifest.json (with
// the code's SHA-256 filled in), README.md, ui.html and the .wasm.
func publish(v version, id, target string) (kind string, size int, sum string, err error) {
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", 0, "", err
	}
	mf := filepath.Join(v.dir, "manifest.json")
	// a copy, so publishing the same version twice starts from the source
	var m map[string]any
	b, _ := json.Marshal(v.m)
	_ = json.Unmarshal(b, &m)
	kind = "light"
	if _, hasCode := m["code"]; hasCode {
		code, ok := m["code"].(map[string]any)
		if !ok || code["wasm"] != id+".wasm" {
			return "", 0, "", fmt.Errorf("%s: code.wasm must be %q", mf, id+".wasm")
		}
		kind = "sandboxed"
		src := v.dir
		if st, err := os.Stat(filepath.Join(v.dir, "wasm")); err == nil && st.IsDir() {
			src, kind = filepath.Join(v.dir, "wasm"), "native"
		}
		wasm := filepath.Join(target, id+".wasm")
		cmd := exec.Command("go", "build", "-trimpath", "-buildmode=c-shared", "-ldflags=-s -w", "-o", wasm, "./"+filepath.ToSlash(src))
		cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return "", 0, "", fmt.Errorf("building %s: %w", id, err)
		}
		wb, err := os.ReadFile(wasm)
		if err != nil {
			return "", 0, "", err
		}
		h := sha256.Sum256(wb)
		sum, size = hex.EncodeToString(h[:]), len(wb)
		code["sha256"] = sum
	} else if _, ok := m["fetch"].(map[string]any); !ok {
		return "", 0, "", fmt.Errorf("%s: a plugin needs fetch (Light) or code", mf)
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(target, "manifest.json"), append(mb, '\n'), 0o644); err != nil {
		return "", 0, "", err
	}
	// an older version without files of its own uses the plugin's
	pluginDir := v.dir
	if filepath.Base(filepath.Dir(v.dir)) == "older" {
		pluginDir = filepath.Dir(filepath.Dir(v.dir))
	}
	find := func(name string) string {
		if _, err := os.Stat(filepath.Join(v.dir, name)); err == nil {
			return filepath.Join(v.dir, name)
		}
		return filepath.Join(pluginDir, name)
	}
	if u, ok := m["ui"].(string); ok && u != "" {
		if err := copyUI(find(u), filepath.Join(target, u)); err != nil {
			return "", 0, "", fmt.Errorf("%s: %w", id, err)
		}
	}
	if rb, err := os.ReadFile(find("README.md")); err == nil {
		if err := os.WriteFile(filepath.Join(target, "README.md"), rb, 0o644); err != nil {
			return "", 0, "", err
		}
	}
	return kind, size, sum, nil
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
