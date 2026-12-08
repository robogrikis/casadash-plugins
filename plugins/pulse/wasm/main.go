// WebAssembly build of the Pulse plugin (see tools/dist).
package main

import (
	"github.com/robogrikis/casadash-plugins/plugins/pulse"
	"github.com/robogrikis/casadash-plugins/sdk"
)

func init() { sdk.Handle(pulse.Run) }

func main() {}
