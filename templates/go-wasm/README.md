# HTTP check (template)

The smallest useful code plugin: it requests a URL and shows the HTTP status and how long the answer took. Copy this folder to `plugins/<your-id>/` to start your own.

## Files

- `manifest.json`: name, settings and `code`. `sha256` is filled in by `build.sh`.
- `main.go`: registers one function with `sdk.Handle`. It gets the settings and returns what the widget shows. Use `in.Fetch` / `in.GetJSON` for HTTP.
- `main_test.go`: a normal Go test. `sdk.FetchFunc` answers the plugin's requests, so no server is needed.

## Build and try

```bash
go test ./templates/go-wasm/
./build.sh            # builds every plugin into dist/
```

Then serve `dist/` (for example `python3 -m http.server -d dist 8000`) and install `http://<this machine>:8000/http-check/manifest.json` in **CasaDash → Settings → Plugins → Install from a URL**.
