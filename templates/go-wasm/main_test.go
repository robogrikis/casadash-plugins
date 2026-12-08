//go:build !wasip1

package main

import (
	"testing"

	"github.com/robogrikis/casadash-plugins/sdk"
)

func TestRun(t *testing.T) {
	sdk.FetchFunc = func(r sdk.Request) (sdk.Response, error) {
		return sdk.Response{Status: 204}, nil
	}
	out, err := sdk.Call(sdk.Input{Settings: map[string]any{"url": "http://192.168.1.10"}})
	if err != nil || out.Error != "" || out.Stats[0].Value != "204" {
		t.Fatalf("%+v %v", out, err)
	}
}
