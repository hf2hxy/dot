//go:build !dotdebug

package main

// startDebugServer is a no-op in release builds; see debugserver.go
// (go build -tags dotdebug).
func startDebugServer() {}
