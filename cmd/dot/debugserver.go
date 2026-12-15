//go:build dotdebug

package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/http/pprof"
	"os"
	"runtime"
	"time"

	"gioui.org/gpu"

	"dot/internal/ui"
)

// Built with -tags dotdebug and run with DOT_DEBUG set, dot serves
// memory diagnostics on localhost only:
//
//	/debug/dot/mem       Go memory totals and the picture caches, as JSON
//	/debug/pprof/        the standard Go profiles (heap, goroutine, ...)
//
// e.g. go tool pprof -top http://127.0.0.1:6060/debug/pprof/heap
// DOT_DEBUG_ADDR changes the address (default 127.0.0.1:6060).
func startDebugServer() {
	if os.Getenv("DOT_DEBUG") == "" {
		return
	}
	addr := os.Getenv("DOT_DEBUG_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6060"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	mux.HandleFunc("/debug/dot/mem", memReport)
	go func() {
		log.Printf("dot: debug server on http://%s/debug/dot/mem", addr)
		if err := http.ListenAndServe(addr, mux); err != nil {
			log.Printf("dot: debug server: %v", err)
		}
	}()
}

func memReport(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("gc") == "1" { // collect first, to see live memory only
		runtime.GC()
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	const mb = 1 << 20
	rep := map[string]any{
		"time":   time.Now().Format(time.RFC3339),
		"uptime": time.Since(started).Round(time.Second).String(),
		"go": map[string]any{
			"heap_alloc_mb":    m.HeapAlloc / mb, // live + not yet collected
			"heap_inuse_mb":    m.HeapInuse / mb,
			"heap_idle_mb":     m.HeapIdle / mb,
			"heap_released_mb": m.HeapReleased / mb, // returned to the OS
			"heap_objects":     m.HeapObjects,
			"stack_inuse_mb":   m.StackInuse / mb,
			"sys_mb":           m.Sys / mb, // everything the Go runtime mapped
			"num_gc":           m.NumGC,
			"goroutines":       runtime.NumGoroutine(),
		},
		"caches": ui.CacheStats(),
		"gpu":    gpu.Stats(), // live GPU textures and buffers
	}
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(rep)
}

var started = time.Now()
