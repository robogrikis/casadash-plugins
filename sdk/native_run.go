//go:build !wasip1

package sdk

import "context"

// NativeFunc is how CasaDash calls a plugin built into it: the same JSON
// input and output as in WebAssembly, and fetch/log functions that apply the
// same rules (allowed hosts, limits, secrets scrubbed from logs), plus lan
// for LAN operations (refused unless the plugin may use them; see LAN).
type NativeFunc = func(ctx context.Context, input []byte, fetch func(req []byte) []byte, lan func(req []byte) []byte, log func(string)) []byte

// Native wraps a plugin's run function so CasaDash can compile it in and run
// it at full speed, without the WebAssembly sandbox. Only plugins shipped
// inside CasaDash itself run this way; nothing downloaded ever does. The
// plugin must use in.Fetch / in.GetJSON / in.Log (not the package
// functions), because several runs can happen at once.
func Native(fn func(Input) (Output, error)) NativeFunc {
	return func(_ context.Context, input []byte, fetch func([]byte) []byte, lan func([]byte) []byte, log func(string)) []byte {
		return runWith(fn, input, func(in *Input) {
			in.fetch = func(r Request) (Response, error) {
				return fetchVia(func(b []byte) ([]byte, error) { return fetch(b), nil }, r)
			}
			in.lan = func(r LANRequest) (LANResponse, error) {
				if lan == nil {
					return LANResponse{}, errLANNotNative
				}
				return lanVia(lan, r)
			}
			in.log = log
		})
	}
}
