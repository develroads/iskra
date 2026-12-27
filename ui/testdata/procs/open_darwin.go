package main

import "time"

// Open is this system's processes.
func Open() (Source, error) { return psSource{"/bin/ps", 5 * time.Second}, nil }
