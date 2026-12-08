// Package ui holds casadash.js, the helper for a plugin's own widget UI, and
// puts it inline into ui.html (the UI's security policy blocks loading files).
package ui

import (
	"bytes"
	_ "embed"
)

//go:embed casadash.js
var Script []byte

var tag = []byte(`<script src="casadash.js"></script>`)

// Inline replaces <script src="casadash.js"></script> in html with the
// helper's source. Any "</script" inside the helper is written as
// "<\/script" so it cannot end the inline script early.
func Inline(html []byte) []byte {
	if !bytes.Contains(html, tag) {
		return html
	}
	js := bytes.ReplaceAll(Script, []byte("</script"), []byte(`<\/script`))
	return bytes.ReplaceAll(html, tag, append(append([]byte("<script>\n"), js...), []byte("</script>")...))
}
