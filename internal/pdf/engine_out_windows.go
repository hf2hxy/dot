package pdf

import "io"

// engineOut is where PDFium's console output goes: nowhere. dot.exe is a
// windowed app, with no console, so its stdout and stderr aren't valid
// handles, and the WebAssembly runtime refuses to start PDFium with them
// ("GetFileType /dev/stdout: The handle is invalid"): no PDF would open.
func engineOut() io.Writer { return io.Discard }
