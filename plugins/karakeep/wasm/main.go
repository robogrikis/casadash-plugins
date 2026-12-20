// WebAssembly build of the Karakeep plugin (see tools/dist).
package main

import (
	"github.com/robogrikis/casadash-plugins/plugins/karakeep"
	"github.com/robogrikis/casadash-plugins/sdk"
)

func init() { sdk.Handle(karakeep.Run) }

func main() {}
