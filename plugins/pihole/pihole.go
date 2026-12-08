// Pi-hole v6 for CasaDash: queries and blocked requests today.
//
// Pi-hole v6 needs a login: POST /api/auth with the password gives a session
// id (sid) that the next requests send. Sessions are limited, so the plugin
// logs out again at the end of every run.
//
// It is built two ways: as WebAssembly (./wasm) for any CasaDash that
// installs it, and compiled into CasaDash itself as a native plugin.
package pihole

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// Files holds manifest.json and README.md, for CasaDash's native build.
//
//go:embed manifest.json README.md
var Files embed.FS

type summary struct {
	Queries struct {
		Total          float64 `json:"total"`
		Blocked        float64 `json:"blocked"`
		PercentBlocked float64 `json:"percent_blocked"`
		UniqueDomains  float64 `json:"unique_domains"`
	} `json:"queries"`
	Clients struct {
		Active float64 `json:"active"`
	} `json:"clients"`
	Gravity struct {
		DomainsBeingBlocked float64 `json:"domains_being_blocked"`
	} `json:"gravity"`
}

// Run is one refresh (or action) of a widget.
func Run(in sdk.Input) (sdk.Output, error) {
	base := strings.TrimRight(in.String("url"), "/")
	insecure := in.Bool("insecure")
	headers := map[string]string{"Accept": "application/json"}

	if pw := in.String("password"); pw != "" {
		body, _ := json.Marshal(map[string]string{"password": pw})
		resp, err := in.Fetch(sdk.Request{Method: "POST", URL: base + "/api/auth", Body: string(body),
			Headers: map[string]string{"Content-Type": "application/json"}, Insecure: insecure})
		if err != nil {
			return sdk.Output{}, err
		}
		if resp.Status == 401 {
			return sdk.Output{}, fmt.Errorf("Pi-hole refused the password (use an app password: Settings → Web interface / API)")
		}
		if !resp.OK() {
			return sdk.Output{}, sdk.HTTPError(resp)
		}
		var auth struct {
			Session struct {
				Valid bool   `json:"valid"`
				SID   string `json:"sid"`
			} `json:"session"`
		}
		if err := resp.JSON(&auth); err != nil {
			return sdk.Output{}, err
		}
		if !auth.Session.Valid || auth.Session.SID == "" {
			return sdk.Output{}, fmt.Errorf("Pi-hole did not open a session (check the password)")
		}
		headers["X-FTL-SID"] = auth.Session.SID
		defer func() {
			_, _ = in.Fetch(sdk.Request{Method: "DELETE", URL: base + "/api/auth", Headers: headers, Insecure: insecure})
		}()
	}

	switch in.Action {
	case "pause", "resume":
		body := `{"blocking":false,"timer":300}`
		msg := "Ad blocking paused for 5 minutes"
		if in.Action == "resume" {
			body, msg = `{"blocking":true,"timer":null}`, "Ad blocking is on again"
		}
		h := map[string]string{"Content-Type": "application/json"}
		for k, v := range headers {
			h[k] = v
		}
		resp, err := in.Fetch(sdk.Request{Method: "POST", URL: base + "/api/dns/blocking", Body: body, Headers: h, Insecure: insecure})
		if err != nil {
			return sdk.Output{}, err
		}
		if !resp.OK() {
			return sdk.Output{}, sdk.HTTPError(resp)
		}
		return sdk.Output{Title: msg}, nil
	case "":
	default:
		return sdk.Output{}, fmt.Errorf("unknown action %q", in.Action)
	}

	blocking := "–"
	if resp, err := in.Fetch(sdk.Request{URL: base + "/api/dns/blocking", Headers: headers, Insecure: insecure}); err == nil && resp.OK() {
		var b struct {
			Blocking string   `json:"blocking"`
			Timer    *float64 `json:"timer"`
		}
		if resp.JSON(&b) == nil && b.Blocking != "" {
			blocking = b.Blocking
			if b.Timer != nil && *b.Timer > 0 {
				blocking += fmt.Sprintf(" (%.0fs)", *b.Timer)
			}
		}
	}

	resp, err := in.Fetch(sdk.Request{URL: base + "/api/stats/summary", Headers: headers, Insecure: insecure})
	if err != nil {
		return sdk.Output{}, err
	}
	if resp.Status == 401 {
		return sdk.Output{}, fmt.Errorf("Pi-hole needs a password: set it in the widget settings")
	}
	if !resp.OK() {
		return sdk.Output{}, sdk.HTTPError(resp)
	}
	var s summary
	if err := resp.JSON(&s); err != nil {
		return sdk.Output{}, err
	}
	return sdk.Output{
		Title: "Pi-hole",
		Link:  base + "/admin/",
		Stats: []sdk.Stat{
			{Label: "Queries today", Value: thousands(s.Queries.Total)},
			{Label: "Blocked", Value: thousands(s.Queries.Blocked)},
			{Label: "Clients", Value: thousands(s.Clients.Active)},
			{Label: "On blocklist", Value: thousands(s.Gravity.DomainsBeingBlocked)},
			{Label: "Blocking", Value: blocking},
		},
		Meters: []sdk.Meter{{Label: "Blocked", Percent: s.Queries.PercentBlocked, Value: fmt.Sprintf("%.1f%%", s.Queries.PercentBlocked)}},
	}, nil
}

func thousands(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}
