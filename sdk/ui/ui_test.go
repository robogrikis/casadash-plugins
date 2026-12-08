package ui

import (
	"bytes"
	"testing"
)

func TestInline(t *testing.T) {
	out := Inline([]byte(`<p>x</p><script src="casadash.js"></script><script>casadash.onUpdate(()=>{})</script>`))
	if bytes.Contains(out, []byte(`src="casadash.js"`)) || !bytes.Contains(out, []byte("const casadash")) {
		t.Fatalf("helper not inlined")
	}
	// only the helper's own closing tag and the page's script tag end scripts
	if n := bytes.Count(out, []byte("</script")); n != 2 {
		t.Errorf("%d closing script tags, want 2", n)
	}
	if string(Inline([]byte("<p>no helper</p>"))) != "<p>no helper</p>" {
		t.Error("page without the helper changed")
	}
}
