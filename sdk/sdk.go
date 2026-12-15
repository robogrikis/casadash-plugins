// Package sdk is the Go SDK for CasaDash code plugins.
//
// A plugin is a Go program built for WebAssembly:
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o myplugin.wasm .
//
// It registers one function with Handle in init(). CasaDash calls it each
// time the widget needs data, with the widget's settings, and shows what it
// returns: stats, meters and a list. The plugin reaches the network only
// through Fetch, and only the hosts CasaDash allows (see docs/plugins.md in
// the CasaDash repository).
//
// Use in.Fetch, in.GetJSON and in.Log rather than the package functions:
// they work both in WebAssembly and when CasaDash builds the plugin in
// natively (see Native), where several runs can happen at once.
package sdk

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// Input is what CasaDash passes to a run.
type Input struct {
	Settings map[string]any `json:"settings"`
	Now      time.Time      `json:"now"`
	// Action is set when the admin pressed one of the plugin's actions
	// (declared in manifest.json); empty for a normal refresh.
	Action string `json:"action,omitempty"`
	// State is what the plugin returned as Output.State on its last run for
	// this widget (empty the first time). CasaDash keeps it per widget.
	State json.RawMessage `json:"state,omitempty"`
	// Dismissed are the keys of this widget's suggestions the admin turned
	// down, so the plugin can leave them out of what it shows too.
	Dismissed []string `json:"dismissed,omitempty"`

	// set for native runs (see Native); nil in WebAssembly
	fetch func(Request) (Response, error)
	lan   func(LANRequest) (LANResponse, error)
	log   func(string)
}

// IsDismissed reports whether the admin dismissed the suggestion with this key.
func (in Input) IsDismissed(key string) bool {
	for _, k := range in.Dismissed {
		if k == key {
			return true
		}
	}
	return false
}

// GetState decodes Input.State into v; it leaves v alone when there is none.
func (in Input) GetState(v any) error {
	if len(in.State) == 0 || string(in.State) == "null" {
		return nil
	}
	return json.Unmarshal(in.State, v)
}

// Fetch makes an HTTP request through CasaDash for this run.
func (in Input) Fetch(req Request) (Response, error) {
	if in.fetch != nil {
		return in.fetch(req)
	}
	return Fetch(req)
}

// GetJSON fetches a URL for this run and decodes a 2xx JSON answer into v.
func (in Input) GetJSON(url string, headers map[string]string, v any) error {
	return getJSON(in.Fetch, url, headers, v)
}

// Log writes a line to the CasaDash server log (a few lines per run).
func (in Input) Log(format string, args ...any) {
	if in.log != nil {
		in.log(fmt.Sprintf(format, args...))
		return
	}
	Log(format, args...)
}

// String returns a text, url, select or secret setting.
func (in Input) String(key string) string {
	switch v := in.Settings[key].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// Number returns a number setting.
func (in Input) Number(key string) float64 {
	switch v := in.Settings[key].(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

// Bool returns a bool setting.
func (in Input) Bool(key string) bool {
	b, _ := in.Settings[key].(bool)
	return b
}

// Output is what the widget shows. Every part is optional.
type Output struct {
	Title  string  `json:"title,omitempty"`
	Link   string  `json:"link,omitempty"`
	Stats  []Stat  `json:"stats,omitempty"`
	Meters []Meter `json:"meters,omitempty"`
	Items  []Item  `json:"items,omitempty"`
	// Data is passed to the plugin's own UI (ui.html), if it has one.
	Data any `json:"data,omitempty"`
	// Suggestions are links the plugin proposes as app tiles. CasaDash shows
	// them to the admin, who adds or dismisses each one.
	Suggestions []Suggestion `json:"suggestions,omitempty"`
	// Found are values the plugin found for its own text or url settings,
	// e.g. a device's address. The widget editor shows them to the admin,
	// to copy or use; they are never shown to visitors.
	Found map[string]string `json:"found,omitempty"`
	// State is kept by CasaDash for this widget (at most 64 KB as JSON) and
	// given back as Input.State on the next run. nil keeps the old state.
	State any    `json:"state,omitempty"`
	Error string `json:"error,omitempty"`
}

// Suggestion is a link proposed as an app tile.
type Suggestion struct {
	// Key identifies the suggestion across runs (e.g. "port:6969"), so a
	// dismissed suggestion stays dismissed.
	Key         string `json:"key"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon,omitempty"`
	Description string `json:"description,omitempty"`
}

// Stat is a big number with a label, e.g. "Blocked today: 1,234".
type Stat struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Meter is a bar, e.g. "CPU 42%". Value is the text shown next to the label;
// empty shows the percent.
type Meter struct {
	Label   string  `json:"label"`
	Value   string  `json:"value,omitempty"`
	Percent float64 `json:"percent"`
}

// Item is one line of the list.
type Item struct {
	Title string `json:"title"`
	Link  string `json:"link,omitempty"`
	Meta  string `json:"meta,omitempty"`
}

// Request is an HTTP request made through CasaDash.
type Request struct {
	Method  string            `json:"method,omitempty"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
	// Insecure skips TLS certificate checks. Only set it from a setting the
	// user ticked (for self-signed certificates).
	Insecure bool `json:"insecure,omitempty"`
}

// Response is the answer. Fetch returns an error for network problems and
// refused hosts, not for HTTP error statuses: check Status.
type Response struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body"`
	Error   string            `json:"error,omitempty"`
}

// JSON decodes the body.
func (r Response) JSON(v any) error {
	if err := json.Unmarshal([]byte(r.Body), v); err != nil {
		return fmt.Errorf("response is not JSON: %w", err)
	}
	return nil
}

// OK reports a 2xx status.
func (r Response) OK() bool { return r.Status >= 200 && r.Status < 300 }

var handler func(Input) (Output, error)

// Handle registers the plugin's function. Call it from init().
func Handle(fn func(Input) (Output, error)) { handler = fn }

// Fetch makes an HTTP request through CasaDash. Prefer in.Fetch.
func Fetch(req Request) (Response, error) { return fetchVia(fetchImpl, req) }

// fetchVia sends a request through a JSON transport (the host function in
// WebAssembly, CasaDash's fetch for native runs).
func fetchVia(impl func([]byte) ([]byte, error), req Request) (Response, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	raw, err := impl(b)
	if err != nil {
		return Response{}, err
	}
	var resp Response
	if err := json.Unmarshal(raw, &resp); err != nil {
		return Response{}, fmt.Errorf("bad response from CasaDash: %w", err)
	}
	if resp.Error != "" {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

// GetJSON fetches a URL and decodes a 2xx JSON answer into v. Prefer in.GetJSON.
func GetJSON(url string, headers map[string]string, v any) error {
	return getJSON(Fetch, url, headers, v)
}

func getJSON(fetch func(Request) (Response, error), url string, headers map[string]string, v any) error {
	resp, err := fetch(Request{URL: url, Headers: headers})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return HTTPError(resp)
	}
	return resp.JSON(v)
}

// HTTPError turns a non-2xx response into a short error.
func HTTPError(resp Response) error {
	body := resp.Body
	if len(body) > 200 {
		body = body[:200] + "…"
	}
	switch resp.Status {
	case 401, 403:
		return fmt.Errorf("HTTP %d: check the API key or password", resp.Status)
	}
	return fmt.Errorf("HTTP %d: %s", resp.Status, body)
}

// Log writes a line to the CasaDash server log (a few lines per run).
func Log(format string, args ...any) { logImpl(fmt.Sprintf(format, args...)) }

// run executes the handler on one JSON input and returns the JSON output.
func run(in []byte) []byte { return runWith(handler, in, nil) }

// runWith runs fn on one JSON input; prep may attach per-run functions.
func runWith(fn func(Input) (Output, error), in []byte, prep func(*Input)) []byte {
	var input Input
	var out Output
	switch err := json.Unmarshal(in, &input); {
	case err != nil:
		out.Error = "bad input: " + err.Error()
	case fn == nil:
		out.Error = "the plugin did not call sdk.Handle"
	default:
		if prep != nil {
			prep(&input)
		}
		if out, err = safeCall(fn, input); err != nil {
			out = Output{Error: err.Error()}
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		b, _ = json.Marshal(Output{Error: err.Error()})
	}
	return b
}

func safeCall(fn func(Input) (Output, error), in Input) (out Output, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("plugin crashed: %v", r)
		}
	}()
	return fn(in)
}
