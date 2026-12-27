package main

// Open is this system's processes.
func Open() (Source, error) { return newProcSource("/proc") }
