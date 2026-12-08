//go:build !wasip1

package sdk

// Outside WebAssembly (in tests) Fetch calls FetchFunc and Log prints
// nothing, so plugins can be tested with plain `go test`.

import "encoding/json"

// FetchFunc answers Fetch in tests.
var FetchFunc func(Request) (Response, error)

// Call runs the registered handler like CasaDash would, through JSON.
func Call(in Input) (Output, error) {
	b, _ := json.Marshal(in)
	var out Output
	err := json.Unmarshal(run(b), &out)
	return out, err
}

func fetchImpl(req []byte) ([]byte, error) {
	if FetchFunc == nil {
		return nil, errFetchRefused
	}
	var r Request
	if err := json.Unmarshal(req, &r); err != nil {
		return nil, err
	}
	resp, err := FetchFunc(r)
	if err != nil {
		resp.Error = err.Error()
	}
	return json.Marshal(resp)
}

func logImpl(string) {}
