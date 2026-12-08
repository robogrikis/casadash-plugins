# CasaDash plugins

Code plugins for [CasaDash](https://github.com/robogrikis/casadash), the homelab dashboard you set up from the browser, plus the Go SDK and a template to write your own.

CasaDash has two kinds of plugins:

- **No-code plugins** are a small `manifest.json`: one request, and templates that pick what to show. They ship inside CasaDash (RSS, GitHub releases, Jellyfin, Radarr, Sonarr, Overseerr, Immich, SABnzbd).
- **Code plugins** live here. They are small programs compiled to WebAssembly, for apps that need a login first or more logic. CasaDash runs them in a sandbox: no files, limited memory and time, and they can only contact the address you type into their settings.

## Plugins

| Plugin | What it shows | Install URL |
|---|---|---|
| [Pulse](plugins/pulse/README.md) | What [Pulse](https://github.com/rcourtman/Pulse) monitors: up/down counts, host CPU and RAM, alerts | `https://raw.githubusercontent.com/robogrikis/casadash-plugins/dist/pulse/manifest.json` |
| [Pi-hole](plugins/pihole/README.md) | Pi-hole v6: queries, blocked, clients, blocklist size | `https://raw.githubusercontent.com/robogrikis/casadash-plugins/dist/pihole/manifest.json` |

To install one: **CasaDash → Settings → Plugins → Install from a URL**, paste the install URL, then **Add widget**. Each plugin's README explains its settings. Code plugins need CasaDash 0.4 or newer.

## Write a plugin

You need [Go](https://go.dev/dl/) 1.24 or newer.

1. Copy `templates/go-wasm/` to `plugins/<your-id>/` and set `id`, `name` and `code.wasm` (`<your-id>.wasm`) in its `manifest.json`.
2. Write `run()` in `main.go`. It gets the settings (`in.String("url")`, `in.Number(...)`, `in.Bool(...)`) and returns an `sdk.Output`: `Stats`, `Meters` and `Items`, all optional. Use `sdk.Fetch` or `sdk.GetJSON` for HTTP.
3. Test it like any Go code: set `sdk.FetchFunc` to fake the API and call `sdk.Call(...)` (see the tests next to each plugin).
4. `./build.sh` runs the tests and builds everything into `dist/`. To try it in CasaDash, serve that folder, e.g. `python3 -m http.server -d dist 8000`, and install `http://<this machine>:8000/<your-id>/manifest.json`.

The manifest format, the sandbox rules and the ABI (for other languages) are in [CasaDash's docs/plugins.md](https://github.com/robogrikis/casadash/blob/main/docs/plugins.md).

Pull requests with new plugins are welcome. Please include a README that explains setup in plain words, a test with a sample API answer (use placeholders like `192.168.1.x`, never real addresses or keys), and say if the change was AI-assisted.

## How releases work

On every push to `main`, CI runs the tests, builds all plugins with `go run ./tools/dist`, and publishes `dist/` to the `dist` branch: each plugin gets `manifest.json` (with the SHA-256 of its `.wasm` filled in), `README.md` and the `.wasm`, plus a `catalog.json` listing them all. CasaDash refuses a module that doesn't match its checksum.

## License

[AGPL-3.0-or-later](LICENSE), like CasaDash. `plugins/pulse/parse.go` comes from CasaDash's built-in Pulse widget.
