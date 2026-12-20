# CasaDash plugins

Every plugin for [CasaDash](https://github.com/robogrikis/casadash), the homelab dashboard you set up from the browser, lives here, together with the Go SDK and a template to write your own. CasaDash itself ships with no plugin switched on: you pick what you need in **Settings → Plugins**, which lists this repository's plugins.

## Three kinds of plugins

| Kind | What it is | Good to know |
|---|---|---|
| **Light** | A `manifest.json`, no code: one request, and templates that pick what to show. It can have its own layout (`ui.html`) and buttons that send one declared request. | The safest and lightest kind. Anyone can write one. |
| **Sandboxed** | A small program compiled to WebAssembly, for apps that need a login first or more logic. CasaDash runs it in a sandbox: no files, limited memory and time, and it can only contact the addresses it is allowed to. | Safe even from strangers. Each one uses some memory (the sandbox, and up to 256 MB while it runs), which adds up if you run many on a small LXC. |
| **Native** | A Sandboxed plugin's Go code compiled straight into CasaDash. | The fastest, and light on memory. It runs with CasaDash's own access, so it is only as safe as its review: only plugins reviewed into this repository become Native. Its updates come with CasaDash updates. |

Plugins from this repository are **verified**: checked by the CasaDash project. You can also add other people's plugin repositories in CasaDash (see below); their plugins show as *not verified*.

## Plugins

| Plugin | Kind | What it shows |
|---|---|---|
| [Pulse](plugins/pulse/README.md) | Native | What [Pulse](https://github.com/rcourtman/Pulse) monitors: alerts, up/down counts, host meters, and tabs for VMs & LXC, Docker and storage |
| [Pi-hole](plugins/pihole/README.md) | Native | Pi-hole v6: queries, blocked, clients, blocklist size; pause and resume blocking |
| [PS5](plugins/ps5/README.md) | Native | A jailbroken PS5 on your network: on or in rest mode, what it runs, and its homebrew web pages as suggested apps |
| [Calendar](plugins/calendar/README.md) | Sandboxed | What's coming up: iCal calendars, and upcoming episodes, movies and albums from Sonarr, Radarr and Lidarr |
| [Karakeep](plugins/karakeep/README.md) | Native | Your bookmarks: how many, saved this week, and the newest ones (all, favourites, archive or one list) |
| [RSS feed](plugins/rss/README.md) | Light | The latest items from one or more RSS or Atom feeds, as a list, cards with pictures or compact rows (cards need CasaDash 0.20) |
| [GitHub releases](plugins/github-releases/README.md) | Light | Recent releases of a GitHub project |
| [Jellyfin](plugins/jellyfin/README.md) | Light | How many movies, shows, episodes and songs your library has |
| [Radarr](plugins/radarr/README.md) | Light | Radarr's download queue |
| [Sonarr](plugins/sonarr/README.md) | Light | Sonarr's download queue |
| [Overseerr / Jellyseerr](plugins/overseerr/README.md) | Light | Requests: pending, processing, available |
| [Immich](plugins/immich/README.md) | Light | Photos, videos and storage used |
| [SABnzbd](plugins/sabnzbd/README.md) | Light | Download speed, what is left and time remaining |

To install one: open **CasaDash → Settings → Plugins**, pick it under *casadash-plugins*, **Install**, then **Add widget**. Each plugin's README explains its settings. Installing a Light or Sandboxed plugin needs internet; Native ones are already inside CasaDash and install offline.

On CasaDash 0.7 and older, Pulse and Pi-hole install from here as Sandboxed plugins, and the Light ones ship inside CasaDash. The install link of any plugin is `https://raw.githubusercontent.com/robogrikis/casadash-plugins/dist/<id>/manifest.json`.

## Your own plugin repository

Anyone can publish plugins: put your plugins' folders and a `catalog.json` on any web server or a GitHub branch (copy this repository and run `go run ./tools/dist`, which builds both into `dist/`). In CasaDash, add the link to your `catalog.json` under **Settings → Plugins → Plugin repositories**. Your plugins then appear in the list, marked *not verified*, and CasaDash warns before installing them. Other repositories can offer Light and Sandboxed plugins only: native code can't be downloaded. The catalog format is in [CasaDash's docs/plugins.md](https://github.com/robogrikis/casadash/blob/main/docs/plugins.md#packaging-and-distribution).

## Write a plugin

**A Light plugin** is just `plugins/<your-id>/manifest.json` and a `README.md`; copy `plugins/rss/` or `plugins/sonarr/` and see the manifest format in [CasaDash's docs/plugins.md](https://github.com/robogrikis/casadash/blob/main/docs/plugins.md). The rest of this section is for **Sandboxed** plugins, for which you need [Go](https://go.dev/dl/) 1.24 or newer.

1. Copy `templates/go-wasm/` to `plugins/<your-id>/` and set `id`, `name` and `code.wasm` (`<your-id>.wasm`) in its `manifest.json`.
2. Write `run()` in `main.go`. It gets the settings (`in.String("url")`, `in.Number(...)`, `in.Bool(...)`) and returns an `sdk.Output`: `Stats`, `Meters` and `Items`, all optional. Use `in.Fetch` or `in.GetJSON` for HTTP, and `in.Log` for log lines.
3. Test it like any Go code: set `sdk.FetchFunc` to fake the API and call `sdk.Call(...)` (see the tests next to each plugin).
4. Optional: a widget UI of your own. Add `"ui": "ui.html"` to the manifest, put the data it needs in `out.Data`, and write `ui.html` with `<script src="casadash.js"></script>` (the helper in `sdk/ui/`, inlined by the build): `casadash.onUpdate(({ data, theme }) => ...)` draws, `casadash.open(url)` opens links, `casadash.h(tag, attrs, ...children)` builds elements safely. The UI runs in a locked-down frame with no network, so everything comes from `data`. See `plugins/pulse/ui.html`.
5. Optional: actions, buttons like *Pause*. Declare them in the manifest (`"actions": [{"id": "pause", "label": "Pause 5 min", "confirm": "..."}]`) and handle `in.Action` in `run()`. Only the CasaDash admin can run them, after confirming. See `plugins/pihole`.
6. `./build.sh` runs the tests and builds everything into `dist/`. To try it in CasaDash, serve that folder, e.g. `python3 -m http.server -d dist 8000`, and install `http://<this machine>:8000/<your-id>/manifest.json`.

**Needs a newer CasaDash?** If a new version of a plugin uses something only a newer CasaDash understands (a new manifest field or setting type), add `"minCasaDash": "0.20.0"` (the oldest CasaDash that can run it) to its manifest, and move the previous version's `manifest.json` (and its `README.md`, if it differs) to `plugins/<id>/older/<version>/`, so older CasaDash keeps installing and updating that one. Older versions must be Light plugins. The build publishes every version at `dist/<id>/<version>/`, keeps the one for older CasaDash at `dist/<id>/manifest.json`, and lists them all in the catalog; CasaDash 0.20 and newer pick the newest version they can run, and older CasaDash never sees the new one. A brand-new plugin with only a `minCasaDash` version is listed only for CasaDash versions that can run it. Details: [Minimum CasaDash version](https://github.com/robogrikis/casadash/blob/main/docs/plugins.md#minimum-casadash-version).

The manifest format, the sandbox rules and the ABI (for other languages) are in [CasaDash's docs/plugins.md](https://github.com/robogrikis/casadash/blob/main/docs/plugins.md).

Pull requests with new plugins are welcome. Please include a README that explains setup in plain words, a test with a sample API answer (use placeholders like `192.168.1.x`, never real addresses or keys), and say if the change was AI-assisted.

## How releases work

On every push to `main`, CI runs the tests, builds all plugins with `go run ./tools/dist`, and publishes `dist/` to the `dist` branch: each plugin gets `manifest.json` (for code plugins with the SHA-256 of its `.wasm` filled in), `README.md`, the `.wasm` and its `ui.html` if it has one, plus a `catalog.json` listing them all with their kind. CasaDash refuses a module that doesn't match its checksum.

## License

[AGPL-3.0-or-later](LICENSE), like CasaDash. `plugins/pulse/parse.go` comes from CasaDash's old built-in Pulse widget; the Light plugins shipped inside CasaDash up to 0.7.

## Native plugins

A plugin written as a Go package (like `plugins/pulse/`: the plugin code, plus a small `wasm/main.go` for the WebAssembly build) can also be compiled straight into CasaDash with `sdk.Native(run)`. CasaDash does that only for plugins from this repository that it has reviewed, pinned to a version of this repository, so they update with CasaDash. They run about 100x faster and use far less memory than the sandbox, with the same host rules and secret masking. Nothing is ever downloaded and run natively.

Native plugins have two extras the sandbox can't offer. With `"permissions": {"lan": true}` in the manifest (and the admin's OK at install), `in.LAN` lets CasaDash search the local network for the plugin: find devices with Sony's DDP, check ports of one private address, and read page titles, all under CasaDash's limits (see `plugins/ps5`). Such a plugin has no WebAssembly build and isn't published to `dist/`. Any code plugin, sandboxed or native, can also return `out.Suggestions` (links the admin can add as apps with one click) and `out.State` (a little memory CasaDash keeps per widget and gives back as `in.State` / `in.GetState` on the next run).

Want your plugin to be Native? Write it as a package like Pulse and Pi-hole, open a pull request here, and ask for it in the PR: it gets reviewed like CasaDash's own code. Or keep it Sandboxed, which works from any repository; or build your own CasaDash with it added to `internal/builtin`. Before installing a plugin from anyone, see [how to check a plugin](https://github.com/robogrikis/casadash/blob/main/docs/plugin-review.md).
