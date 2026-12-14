//go:build !wasip1

package pihole

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/robogrikis/casadash-plugins/sdk"
)

func init() { sdk.Handle(Run) }

func TestPihole(t *testing.T) {
	var calls []string
	loggedOut := false
	sdk.FetchFunc = func(r sdk.Request) (sdk.Response, error) {
		calls = append(calls, r.Method+" "+r.URL)
		switch {
		case r.Method == "POST" && r.URL == "http://192.168.1.2/api/auth":
			if !strings.Contains(r.Body, `"0123456789abcdef-test"`) {
				return sdk.Response{Status: 401}, nil
			}
			return sdk.Response{Status: 200, Body: `{"session":{"valid":true,"sid":"sid-1"}}`}, nil
		case r.Method == "DELETE" && r.URL == "http://192.168.1.2/api/auth":
			loggedOut = r.Headers["X-FTL-SID"] == "sid-1"
			return sdk.Response{Status: 204}, nil
		case r.URL == "http://192.168.1.2/api/dns/blocking" && r.Method == "POST":
			if r.Headers["X-FTL-SID"] != "sid-1" || r.Body != `{"blocking":false,"timer":300}` {
				return sdk.Response{Status: 400}, nil
			}
			return sdk.Response{Status: 200, Body: `{"blocking":"disabled","timer":300}`}, nil
		case r.URL == "http://192.168.1.2/api/dns/blocking":
			return sdk.Response{Status: 200, Body: `{"blocking":"enabled","timer":null}`}, nil
		case r.URL == "http://192.168.1.2/api/stats/summary":
			if r.Headers["X-FTL-SID"] != "sid-1" {
				return sdk.Response{Status: 401}, nil
			}
			return sdk.Response{Status: 200, Body: `{"queries":{"total":45678,"blocked":5678,"percent_blocked":12.43,"unique_domains":900},"clients":{"active":14},"gravity":{"domains_being_blocked":123456}}`}, nil
		}
		return sdk.Response{Status: 404}, nil
	}
	out, err := sdk.Call(sdk.Input{Settings: map[string]any{"url": "http://192.168.1.2/", "password": "0123456789abcdef-test"}})
	if err != nil || out.Error != "" {
		t.Fatalf("%+v %v (calls %v)", out, err, calls)
	}
	if out.Stats[0].Value != "45,678" || out.Stats[3].Value != "123,456" || out.Stats[4].Value != "enabled" || out.Meters[0].Value != "12.4%" {
		t.Errorf("output: %+v", out)
	}
	if !loggedOut {
		t.Errorf("session not closed: %v", calls)
	}

	loggedOut = false
	out, err = sdk.Call(sdk.Input{Action: "pause", Settings: map[string]any{"url": "http://192.168.1.2", "password": "0123456789abcdef-test"}})
	if err != nil || out.Error != "" || out.Title != "Ad blocking paused for 5 minutes" || !loggedOut {
		t.Errorf("pause: %+v %v logout=%v", out, err, loggedOut)
	}

	out, _ = sdk.Call(sdk.Input{Settings: map[string]any{"url": "http://192.168.1.2", "password": "wrong"}})
	if !strings.Contains(out.Error, "refused the password") {
		t.Errorf("wrong password: %q", out.Error)
	}
}

// The native build (compiled into CasaDash) fetches through the function
// CasaDash passes in, never the global one, and runs actions too.
func TestNative(t *testing.T) {
	sdk.FetchFunc = nil
	run := sdk.Native(Run)
	var seen []string
	fetch := func(req []byte) []byte {
		var r sdk.Request
		_ = json.Unmarshal(req, &r)
		seen = append(seen, r.Method+" "+strings.TrimPrefix(r.URL, "http://192.168.1.2"))
		resp := sdk.Response{Status: 200, Body: `{}`}
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL, "/api/auth"):
			resp.Body = `{"session":{"valid":true,"sid":"sid-1"}}`
		case r.Method == "POST" && strings.HasSuffix(r.URL, "/api/dns/blocking"):
			if r.Headers["X-FTL-SID"] != "sid-1" {
				resp = sdk.Response{Status: 401}
			} else {
				resp.Body = `{"blocking":"disabled","timer":300}`
			}
		case r.Method == "DELETE":
			resp.Status = 204
		}
		b, _ := json.Marshal(resp)
		return b
	}
	in, _ := json.Marshal(map[string]any{"action": "pause", "settings": map[string]any{"url": "http://192.168.1.2", "password": "0123456789abcdef-test"}})
	var out sdk.Output
	if err := json.Unmarshal(run(context.Background(), in, fetch, nil, func(string) {}), &out); err != nil || out.Error != "" || out.Title == "" {
		t.Fatalf("pause: %+v %v", out, err)
	}
	if got := strings.Join(seen, ","); got != "POST /api/auth,POST /api/dns/blocking,DELETE /api/auth" {
		t.Errorf("requests: %s", got)
	}
	if files, err := Files.ReadDir("."); err != nil || len(files) != 2 {
		t.Errorf("embedded files: %v %v", files, err)
	}
}
