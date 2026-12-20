//go:build !wasip1

package karakeep

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/robogrikis/casadash-plugins/sdk"
)

func init() { sdk.Handle(Run) }

var now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

const base = "http://192.168.1.x:3000"
const key = "0123456789abcdef-test"

// shaped like Karakeep 0.36's answers, cut down
const statsJSON = `{"numBookmarks":1397,"numFavorites":12,"numArchived":40,"numTags":90,"numLists":11,"numHighlights":3,
 "bookmarksByType":{"link":390,"text":5,"asset":2},"topDomains":[{"domain":"github.com","count":80}],
 "bookmarkingActivity":{"thisWeek":7,"thisMonth":30,"thisYear":397,"byHour":[],"byDayOfWeek":[]},"tagUsage":[]}`

const listsJSON = `{"lists":[
 {"id":"l1","name":"Homelab","icon":"🏠","parentId":null,"public":false,"hasCollaborators":false,"userRole":"owner"},
 {"id":"l2","name":"Reading","icon":"📚","parentId":null,"public":false,"hasCollaborators":false,"userRole":"owner"}]}`

const bookmarksJSON = `{"bookmarks":[
 {"id":"b1","createdAt":"2026-12-20T11:30:00.000Z","title":null,"archived":false,"favourited":true,"tags":[],
  "content":{"type":"link","url":"https://www.example.com/post","title":"A post\nwith two lines","imageUrl":"https://example.com/i.png","htmlContent":"<p>long page text</p>"}},
 {"id":"b2","createdAt":"2026-12-18T12:00:00.000Z","title":"My own title","tags":[],
  "content":{"type":"link","url":"https://docs.example.org/x","title":"Crawled title"}},
 {"id":"b3","createdAt":"2026-12-01T12:00:00.000Z","title":null,"tags":[],
  "content":{"type":"text","text":"Remember the milk\nand bread"}},
 {"id":"b4","createdAt":"2025-01-01T12:00:00.000Z","title":null,"tags":[],
  "content":{"type":"asset","assetType":"pdf","assetId":"a1","fileName":"manual.pdf"}},
 {"id":"b5","createdAt":"2026-12-20T11:59:30.000Z","title":null,"tags":[],
  "content":{"type":"link","url":"javascript:alert(1)","title":null}},
 {"id":"b6","createdAt":"2026-12-20T09:00:00.000Z","title":null,"tags":[],
  "content":{"type":"link","url":"https://pending.example.net/a/b","title":null}}
],"nextCursor":null}`

// fake answers by path (after the address, without the query; "*" for any), and what was asked
func fake(t *testing.T, answers map[string]sdk.Response) *[]sdk.Request {
	t.Helper()
	var got []sdk.Request
	sdk.FetchFunc = func(r sdk.Request) (sdk.Response, error) {
		got = append(got, r)
		if !strings.HasPrefix(r.URL, base+"/") {
			return sdk.Response{}, errors.New("host not allowed")
		}
		path, _, _ := strings.Cut(strings.TrimPrefix(r.URL, base), "?")
		if a, ok := answers[path]; ok {
			return a, nil
		}
		if a, ok := answers["*"]; ok {
			return a, nil
		}
		return sdk.Response{Status: 404, Body: `{"code":"NOT_FOUND"}`}, nil
	}
	return &got
}

func call(t *testing.T, settings map[string]any) (sdk.Output, error) {
	t.Helper()
	s := map[string]any{"url": base + "/", "key": key}
	for k, v := range settings {
		s[k] = v
	}
	out, err := sdk.Call(sdk.Input{Settings: s, Now: now})
	if err == nil && out.Error != "" {
		err = errors.New(out.Error)
	}
	return out, err
}

func lines(out sdk.Output) string {
	var b strings.Builder
	for _, it := range out.Items {
		b.WriteString(it.Title + " | " + it.Meta + " | " + it.Link + "\n")
	}
	return b.String()
}

var ok = map[string]sdk.Response{
	"/api/v1/users/me/stats":     {Status: 200, Body: statsJSON},
	"/api/v1/lists":              {Status: 200, Body: listsJSON},
	"/api/v1/lists/l2/bookmarks": {Status: 200, Body: bookmarksJSON},
	"/api/v1/bookmarks":          {Status: 200, Body: bookmarksJSON},
}

func TestStatsAndRecent(t *testing.T) {
	got := fake(t, ok)
	out, err := call(t, map[string]any{"count": 10.0})
	if err != nil || out.Error != "" {
		t.Fatal(err, out.Error)
	}
	if out.Title != "Karakeep" || out.Link != base+"/dashboard/bookmarks" {
		t.Errorf("title/link: %q %q", out.Title, out.Link)
	}
	var st []string
	for _, s := range out.Stats {
		st = append(st, s.Label+"="+s.Value)
	}
	if strings.Join(st, " ") != "Bookmarks=1,397 This week=7 Lists=11 Tags=90" {
		t.Errorf("stats: %v", st)
	}
	want := "A post | example.com · 30m ago | https://www.example.com/post\n" +
		"My own title | docs.example.org · 2d ago | https://docs.example.org/x\n" +
		"Remember the milk | Note · 19d ago | " + base + "/dashboard/preview/b3\n" +
		"manual.pdf | PDF · 23mo ago | " + base + "/dashboard/preview/b4\n" +
		"javascript:alert(1) | just now | " + base + "/dashboard/preview/b5\n" +
		"pending.example.net/a/b | pending.example.net · 3h ago | https://pending.example.net/a/b\n"
	if l := lines(out); l != want {
		t.Errorf("items:\n%s\nwant:\n%s", l, want)
	}
	// read only, key only as the header, small answers
	for _, r := range *got {
		if r.Method != "GET" {
			t.Errorf("%s %s: only GET", r.Method, r.URL)
		}
		if r.Headers["Authorization"] != "Bearer "+key || strings.Contains(r.URL, key) {
			t.Errorf("key handling: %+v", r)
		}
	}
	if len(*got) != 2 || !strings.Contains((*got)[1].URL, "/api/v1/bookmarks?includeContent=false&limit=10&sortOrder=desc") {
		t.Errorf("requests: %+v", *got)
	}
}

func TestSources(t *testing.T) {
	for _, c := range []struct {
		from, query, title, link string
	}{
		{"favourites", "favourited=true", "Karakeep favourites", "/dashboard/favourites"},
		{"archived", "archived=true", "Karakeep archive", "/dashboard/archive"},
		{"unarchived", "archived=false", "Karakeep", "/dashboard/bookmarks"},
	} {
		got := fake(t, ok)
		out, err := call(t, map[string]any{"show": "bookmarks", "from": c.from})
		if err != nil {
			t.Fatal(err)
		}
		if len(*got) != 1 || !strings.Contains((*got)[0].URL, c.query) {
			t.Errorf("%s: %+v", c.from, *got)
		}
		if out.Title != c.title || out.Link != base+c.link || len(out.Stats) != 0 {
			t.Errorf("%s: %q %q %v", c.from, out.Title, out.Link, out.Stats)
		}
		if len(out.Items) != 6 { // default 8, Karakeep sent 6
			t.Errorf("%s: %d items", c.from, len(out.Items))
		}
	}
}

func TestList(t *testing.T) {
	for _, name := range []string{"reading", " Reading ", "📚 Reading", "l2"} {
		got := fake(t, ok)
		out, err := call(t, map[string]any{"show": "bookmarks", "from": "list", "list": name, "count": 2.0, "open": "karakeep"})
		if err != nil || out.Error != "" {
			t.Fatal(name, err, out.Error)
		}
		if out.Title != "📚 Reading" || out.Link != base+"/dashboard/lists/l2" {
			t.Errorf("%q: %q %q", name, out.Title, out.Link)
		}
		if len(*got) != 2 || !strings.HasPrefix((*got)[1].URL, base+"/api/v1/lists/l2/bookmarks?") {
			t.Errorf("%q: %+v", name, *got)
		}
		if lines(out) != "A post | example.com · 30m ago | "+base+"/dashboard/preview/b1\n"+
			"My own title | docs.example.org · 2d ago | "+base+"/dashboard/preview/b2\n" {
			t.Errorf("%q: %s", name, lines(out))
		}
	}
	fake(t, ok)
	_, err := call(t, map[string]any{"from": "list", "list": "Nope"})
	if err == nil || !strings.Contains(err.Error(), `no list called "Nope". Lists: Homelab, Reading`) {
		t.Errorf("unknown list: %v", err)
	}
	_, err = call(t, map[string]any{"from": "list"})
	if err == nil || !strings.Contains(err.Error(), "name of the Karakeep list") {
		t.Errorf("no list: %v", err)
	}
}

func TestOnlyStats(t *testing.T) {
	got := fake(t, ok)
	out, err := call(t, map[string]any{"show": "stats"})
	if err != nil || len(out.Items) != 0 || len(out.Stats) != 4 || len(*got) != 1 {
		t.Fatal(err, out, *got)
	}
}

func TestEmpty(t *testing.T) {
	fake(t, map[string]sdk.Response{"/api/v1/bookmarks": {Status: 200, Body: `{"bookmarks":[],"nextCursor":null}`}})
	out, err := call(t, map[string]any{"show": "bookmarks", "from": "favourites"})
	if err != nil || lines(out) != "No favourites yet |  | \n" {
		t.Fatal(err, lines(out))
	}
}

func TestErrors(t *testing.T) {
	for _, c := range []struct {
		settings map[string]any
		answers  map[string]sdk.Response
		want     string
	}{
		{map[string]any{"url": ""}, nil, "type your Karakeep address"},
		{map[string]any{"url": "192.168.1.x:3000"}, nil, "must start with http"},
		{map[string]any{"key": ""}, nil, "add a Karakeep API key"},
		{nil, map[string]sdk.Response{"*": {Status: 401, Body: `{"code":"UNAUTHORIZED"}`}}, "refused the API key"},
		{nil, map[string]sdk.Response{"*": {Status: 200, Body: `<html>`}}, "wasn't JSON"},
		{nil, map[string]sdk.Response{}, "answered 404"},
		{nil, map[string]sdk.Response{"*": {Status: 500, Body: `boom`}}, "HTTP 500: boom"},
	} {
		fake(t, c.answers)
		_, err := call(t, c.settings)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v, want %q", c.settings, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), key) {
			t.Errorf("error shows the key: %v", err)
		}
	}
}

func TestNumber(t *testing.T) {
	for f, want := range map[float64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1500: "-1,500"} {
		if got := number(f); got != want {
			t.Errorf("%v: %q", f, got)
		}
	}
}

// The native build (compiled into CasaDash) fetches through the function
// CasaDash passes in, never the global one.
func TestNative(t *testing.T) {
	sdk.FetchFunc = nil
	run := sdk.Native(Run)
	var seen []string
	fetch := func(req []byte) []byte {
		var r sdk.Request
		_ = json.Unmarshal(req, &r)
		path, _, _ := strings.Cut(strings.TrimPrefix(r.URL, base), "?")
		seen = append(seen, r.Method+" "+path)
		resp := sdk.Response{Status: 200, Body: bookmarksJSON}
		if path == "/api/v1/users/me/stats" {
			resp.Body = statsJSON
		}
		b, _ := json.Marshal(resp)
		return b
	}
	in, _ := json.Marshal(map[string]any{"now": now, "settings": map[string]any{"url": base, "key": key, "count": 3.0}})
	var out sdk.Output
	if err := json.Unmarshal(run(context.Background(), in, fetch, nil, func(string) {}), &out); err != nil || out.Error != "" {
		t.Fatalf("%+v %v", out, err)
	}
	if len(out.Stats) != 4 || len(out.Items) != 3 {
		t.Errorf("output: %+v", out)
	}
	if got := strings.Join(seen, ","); got != "GET /api/v1/users/me/stats,GET /api/v1/bookmarks" {
		t.Errorf("requests: %s", got)
	}
	if files, err := Files.ReadDir("."); err != nil || len(files) != 2 {
		t.Errorf("embedded files: %v %v", files, err)
	}
}
