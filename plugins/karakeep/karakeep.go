// The Karakeep plugin: bookmark stats and the newest bookmarks (all,
// favourites, archived, or one list) from a Karakeep server.
//
// It contacts only the Karakeep address typed into its settings (CasaDash
// enforces that), at most three requests a run, all GET: it never changes
// bookmarks. The API key stays in a secret setting and is sent only as the
// Authorization header to that address.
//
// It is built two ways: as WebAssembly (./wasm) for any CasaDash that
// installs it, and compiled into CasaDash itself as a native plugin.
package karakeep

import (
	"embed"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// Files holds manifest.json and README.md, for CasaDash's native build.
//
//go:embed manifest.json README.md
var Files embed.FS

// What Karakeep answers; only the fields the widget needs, so decoding
// stays cheap in WebAssembly.
type stats struct {
	NumBookmarks  float64 `json:"numBookmarks"`
	NumFavorites  float64 `json:"numFavorites"`
	NumArchived   float64 `json:"numArchived"`
	NumTags       float64 `json:"numTags"`
	NumLists      float64 `json:"numLists"`
	NumHighlights float64 `json:"numHighlights"`
	Activity      struct {
		ThisWeek  float64 `json:"thisWeek"`
		ThisMonth float64 `json:"thisMonth"`
		ThisYear  float64 `json:"thisYear"`
	} `json:"bookmarkingActivity"`
}

type list struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	ParentID string `json:"parentId"`
}

type bookmark struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Title     string `json:"title"`
	Content   struct {
		Type      string `json:"type"` // link, text, asset
		URL       string `json:"url"`
		Title     string `json:"title"`
		Text      string `json:"text"`
		FileName  string `json:"fileName"`
		SourceURL string `json:"sourceUrl"`
		AssetType string `json:"assetType"`
	} `json:"content"`
}

// Run is one refresh of a widget.
func Run(in sdk.Input) (sdk.Output, error) {
	base := strings.TrimRight(strings.TrimSpace(in.String("url")), "/")
	if base == "" {
		return sdk.Output{}, errors.New("type your Karakeep address in the widget's settings, e.g. http://192.168.1.x:3000")
	}
	if u, err := url.Parse(base); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return sdk.Output{}, errors.New("the Karakeep address must start with http:// or https://")
	}
	key := strings.TrimSpace(in.String("key"))
	if key == "" {
		return sdk.Output{}, errors.New("add a Karakeep API key in the widget's settings (Karakeep → Settings → API Keys)")
	}
	k := client{in: in, base: base, key: key, insecure: in.Bool("insecure")}

	show := in.String("show")
	if show != "stats" && show != "bookmarks" {
		show = "both"
	}
	count := int(in.Number("count"))
	if count < 1 || count > 30 {
		count = 8
	}

	out := sdk.Output{Title: "Karakeep", Link: base + "/dashboard/bookmarks"}
	if show != "bookmarks" {
		var st stats
		if err := k.get("/api/v1/users/me/stats", &st); err != nil {
			return sdk.Output{}, err
		}
		out.Stats = []sdk.Stat{
			{Label: "Bookmarks", Value: number(st.NumBookmarks)},
			{Label: "This week", Value: number(st.Activity.ThisWeek)},
			{Label: "Lists", Value: number(st.NumLists)},
			{Label: "Tags", Value: number(st.NumTags)},
		}
	}
	if show == "stats" {
		return out, nil
	}

	q := url.Values{}
	q.Set("limit", strconv.Itoa(count))
	q.Set("sortOrder", "desc")
	q.Set("includeContent", "false") // without it, older Karakeeps send each page's text
	path := "/api/v1/bookmarks"
	empty := "No bookmarks yet"
	switch in.String("from") {
	case "favourites":
		q.Set("favourited", "true")
		out.Title, out.Link, empty = "Karakeep favourites", base+"/dashboard/favourites", "No favourites yet"
	case "archived":
		q.Set("archived", "true")
		out.Title, out.Link, empty = "Karakeep archive", base+"/dashboard/archive", "Nothing archived yet"
	case "unarchived":
		q.Set("archived", "false")
		empty = "Nothing left to read"
	case "list":
		l, err := k.findList(in.String("list"))
		if err != nil {
			return sdk.Output{}, err
		}
		path = "/api/v1/lists/" + url.PathEscape(l.ID) + "/bookmarks"
		out.Title, out.Link, empty = strings.TrimSpace(l.Icon+" "+l.Name), base+"/dashboard/lists/"+url.PathEscape(l.ID), "This list is empty"
	}
	var page struct {
		Bookmarks []bookmark `json:"bookmarks"`
	}
	if err := k.get(path+"?"+q.Encode(), &page); err != nil {
		return sdk.Output{}, err
	}
	openIn := in.String("open")
	for _, b := range page.Bookmarks {
		if len(out.Items) >= count {
			break
		}
		out.Items = append(out.Items, item(b, base, openIn, in.Now))
	}
	if len(out.Items) == 0 {
		out.Items = []sdk.Item{{Title: empty}}
	}
	return out, nil
}

// item: one line of the list. Links open the saved page itself, or the
// bookmark in Karakeep (notes and files always open in Karakeep).
func item(b bookmark, base, openIn string, now time.Time) sdk.Item {
	inKarakeep := base + "/dashboard/preview/" + url.PathEscape(b.ID)
	c := b.Content
	title := firstLine(b.Title)
	var where, link string
	switch c.Type {
	case "link":
		where, link = domain(c.URL), c.URL
		if title == "" {
			title = firstLine(c.Title)
		}
		if title == "" {
			title = strings.TrimPrefix(strings.TrimPrefix(c.URL, "https://"), "http://")
		}
	case "text":
		where = "Note"
		if title == "" {
			title = firstLine(c.Text)
		}
	case "asset":
		where = "File"
		if c.AssetType == "pdf" {
			where = "PDF"
		} else if c.AssetType == "image" {
			where = "Image"
		}
		if title == "" {
			title = c.FileName
		}
	}
	if title == "" {
		title = "Untitled"
	}
	if openIn == "karakeep" || !isWeb(link) {
		link = inKarakeep
	}
	meta := where
	if t, err := time.Parse(time.RFC3339, b.CreatedAt); err == nil {
		if meta != "" {
			meta += " · "
		}
		meta += ago(now.Sub(t))
	}
	return sdk.Item{Title: clip(title, 200), Link: link, Meta: meta}
}

type client struct {
	in       sdk.Input
	base     string
	key      string
	insecure bool
}

func (k client) get(path string, v any) error {
	resp, err := k.in.Fetch(sdk.Request{
		Method:   "GET",
		URL:      k.base + path,
		Headers:  map[string]string{"Authorization": "Bearer " + k.key, "Accept": "application/json"},
		Insecure: k.insecure,
	})
	if err != nil {
		return fmt.Errorf("can't reach Karakeep: %w", err)
	}
	switch {
	case resp.Status == 401 || resp.Status == 403:
		return errors.New("Karakeep refused the API key: check it, or create a new one in Karakeep → Settings → API Keys")
	case resp.Status == 404:
		return errors.New("Karakeep answered 404: check the address (the one you open Karakeep with, without /api)")
	case resp.Status == 429:
		return errors.New("Karakeep says too many requests: try again in a minute")
	case !resp.OK():
		return sdk.HTTPError(resp)
	}
	if err := resp.JSON(v); err != nil {
		return errors.New("Karakeep's answer wasn't JSON: is this the Karakeep address?")
	}
	return nil
}

// findList: the list whose name (case ignored, emoji icon optional) or id
// matches what the user typed.
func (k client) findList(want string) (list, error) {
	want = strings.TrimSpace(want)
	if want == "" {
		return list{}, errors.New("type the name of the Karakeep list to show in the widget's settings")
	}
	var r struct {
		Lists []list `json:"lists"`
	}
	if err := k.get("/api/v1/lists", &r); err != nil {
		return list{}, err
	}
	for _, l := range r.Lists {
		if l.ID == want {
			return l, nil
		}
	}
	for _, l := range r.Lists {
		if strings.EqualFold(l.Name, want) || strings.EqualFold(strings.TrimSpace(l.Icon+" "+l.Name), want) {
			return l, nil
		}
	}
	names := make([]string, 0, len(r.Lists))
	for _, l := range r.Lists {
		if len(names) == 12 {
			names = append(names, "…")
			break
		}
		names = append(names, l.Name)
	}
	if len(names) == 0 {
		return list{}, fmt.Errorf("Karakeep has no list called %q (it has no lists yet)", want)
	}
	return list{}, fmt.Errorf("Karakeep has no list called %q. Lists: %s", want, strings.Join(names, ", "))
}

func isWeb(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func domain(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// number: 1234 → "1,234".
func number(f float64) string {
	s := strconv.FormatInt(int64(f), 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// ago: like CasaDash's own "ago" filter, so the widget matches the others.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 730*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%dy ago", int(d.Hours()/24/365))
}
