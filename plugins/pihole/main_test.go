//go:build !wasip1

package main

import (
	"strings"
	"testing"

	"github.com/robogrikis/casadash-plugins/sdk"
)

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
	if out.Stats[0].Value != "45,678" || out.Stats[3].Value != "123,456" || out.Meters[0].Value != "12.4%" {
		t.Errorf("output: %+v", out)
	}
	if !loggedOut {
		t.Errorf("session not closed: %v", calls)
	}

	out, _ = sdk.Call(sdk.Input{Settings: map[string]any{"url": "http://192.168.1.2", "password": "wrong"}})
	if !strings.Contains(out.Error, "refused the password") {
		t.Errorf("wrong password: %q", out.Error)
	}
}
