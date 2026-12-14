//go:build !wasip1

package sdk

import (
	"context"
	"encoding/json"
	"testing"
)

func TestNativeLANStateSuggestions(t *testing.T) {
	run := Native(func(in Input) (Output, error) {
		var st struct{ N int }
		if err := in.GetState(&st); err != nil {
			return Output{}, err
		}
		r, err := in.LAN(LANRequest{Op: "scan", Host: "192.168.1.9", Ports: []int{80}})
		if err != nil {
			return Output{}, err
		}
		return Output{State: map[string]int{"N": st.N + len(r.Open)},
			Suggestions: []Suggestion{{Key: "port:80", Name: "Web", URL: "http://192.168.1.9/"}}}, nil
	})
	var got LANRequest
	lan := func(b []byte) []byte {
		_ = json.Unmarshal(b, &got)
		return []byte(`{"open":[80]}`)
	}
	in := []byte(`{"settings":{},"state":{"N":2}}`)
	var out struct {
		State       map[string]int `json:"state"`
		Suggestions []Suggestion   `json:"suggestions"`
		Error       string         `json:"error"`
	}
	if err := json.Unmarshal(run(context.Background(), in, nil, lan, func(string) {}), &out); err != nil || out.Error != "" {
		t.Fatalf("%+v %v", out, err)
	}
	if out.State["N"] != 3 || got.Op != "scan" || got.Host != "192.168.1.9" || len(out.Suggestions) != 1 {
		t.Fatalf("state %v, request %+v, suggestions %v", out.State, got, out.Suggestions)
	}

	// no lan from the host: refused, not a crash
	_ = json.Unmarshal(run(context.Background(), in, nil, nil, func(string) {}), &out)
	if out.Error != errLANNotNative.Error() {
		t.Fatalf("without lan: %q", out.Error)
	}
	// the host's refusal comes through as an error
	refuse := func([]byte) []byte { return []byte(`{"error":"not granted"}`) }
	_ = json.Unmarshal(run(context.Background(), in, nil, refuse, func(string) {}), &out)
	if out.Error != "not granted" {
		t.Fatalf("refused: %q", out.Error)
	}
}
