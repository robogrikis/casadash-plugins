// A minimal CasaDash code plugin: checks a URL and shows its HTTP status and
// response time. Copy this folder to start your own plugin.
package main

import (
	"fmt"
	"time"

	"github.com/robogrikis/casadash-plugins/sdk"
)

func init() { sdk.Handle(run) }

func run(in sdk.Input) (sdk.Output, error) {
	url := in.String("url")
	start := time.Now()
	resp, err := sdk.Fetch(sdk.Request{Method: "GET", URL: url})
	if err != nil {
		return sdk.Output{}, err
	}
	took := time.Since(start)
	return sdk.Output{
		Title: "HTTP check",
		Link:  url,
		Stats: []sdk.Stat{
			{Label: "Status", Value: fmt.Sprint(resp.Status)},
			{Label: "Response", Value: fmt.Sprintf("%d ms", took.Milliseconds())},
		},
	}, nil
}

// main is not called: CasaDash loads the module as a library (c-shared).
func main() {}
