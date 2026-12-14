//go:build wasip1

package sdk

import "unsafe"

//go:wasmimport casadash fetch
func hostFetch(ptr, n uint32) int32

//go:wasmimport casadash fetch_read
func hostFetchRead(ptr uint32)

//go:wasmimport casadash log
func hostLog(ptr, n uint32)

// keep holds buffers CasaDash writes into or reads from, so the garbage
// collector leaves them alone. Each run uses a fresh module instance, so
// nothing needs to be freed.
var keep = map[uint32][]byte{}

func ptrOf(b []byte) uint32 {
	if len(b) == 0 {
		return 0
	}
	return uint32(uintptr(unsafe.Pointer(unsafe.SliceData(b))))
}

//go:wasmexport casadash_alloc
func casadashAlloc(n uint32) uint32 {
	b := make([]byte, n+1) // +1: never zero-length
	p := ptrOf(b)
	keep[p] = b
	return p
}

//go:wasmexport casadash_run
func casadashRun(ptr, n uint32) uint64 {
	out := run(keep[ptr][:n])
	p := ptrOf(out)
	keep[p] = out
	return uint64(p)<<32 | uint64(len(out))
}

func fetchImpl(req []byte) ([]byte, error) {
	n := hostFetch(ptrOf(req), uint32(len(req)))
	if n < 0 {
		return nil, errFetchRefused
	}
	buf := make([]byte, n+1)
	hostFetchRead(ptrOf(buf))
	return buf[:n], nil
}

func logImpl(s string) {
	b := []byte(s)
	hostLog(ptrOf(b), uint32(len(b)))
}

// LAN access is never available in WebAssembly.
func lanDefault(LANRequest) (LANResponse, error) { return LANResponse{}, errLANNotNative }
