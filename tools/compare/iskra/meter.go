package main

import (
	"os"
	"runtime"
	"strconv"
)

// meter answers the harness: for each byte on descriptor 3, the allocations and bytes so far on descriptor 4. It is not counted
// in the program's lines.
func meter() {
	if os.Getenv("COMPARE_METER") == "" {
		return
	}
	in, out := os.NewFile(3, "ask"), os.NewFile(4, "say")
	go func() {
		var b [1]byte
		for {
			if n, _ := in.Read(b[:]); n == 0 {
				return
			}
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			out.WriteString(strconv.FormatUint(m.Mallocs, 10) + " " + strconv.FormatUint(m.TotalAlloc, 10) + "\n")
		}
	}()
}
