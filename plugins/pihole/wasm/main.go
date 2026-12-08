// WebAssembly build of the Pi-hole plugin (see tools/dist).
package main

import (
	"github.com/robogrikis/casadash-plugins/plugins/pihole"
	"github.com/robogrikis/casadash-plugins/sdk"
)

func init() { sdk.Handle(pihole.Run) }

func main() {}
