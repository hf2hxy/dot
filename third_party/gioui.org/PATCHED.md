# Patched Gio

Upstream gioui.org v0.10.3, used through the `replace` in dot's go.mod.
Changes, all marked "dot patch":

- app/os_windows.go: a pen (PT_PEN) is reported as pointer.Mouse instead
  of pointer.Touch, so pen strokes draw rather than pan, and pen hover
  updates the cursor. The window also remembers which cursor it shows,
  for the crosshair image below.
- app/dot_cursor*.go, app/os_macos.m, app/os_windows.go:
  app.SetCrosshairImage lets pointer.CursorCrosshair be an image drawn by
  the system (macOS and Windows; elsewhere it reports false). dot uses it
  for the pen dot (a small fixed dot, so the ink trailing it stays hidden),
  which then follows the pen with no lag.
- app/os_macos.m (gio_reapplyCursor): macOS puts the arrow back when the
  app comes to the front again or the pointer comes in from another
  window, and Gio never set its cursor again (re-setting the same cursor
  is skipped). The view remembers the NSCursor it set and sets it again
  on cursorUpdate:, mouseEntered: and windowDidBecomeKey:, and on mouse
  moves (when it isn't current, and outright at most 4 times a second, as
  macOS can show the arrow while reporting ours as current).
- gpu/gpu.go (boundsForTransformedRect): a rectangle under a transform
  that only scales it (no rotation, shear or mirroring) stays a
  rectangle. Upstream, every rectangle clip and every paint under a zoom
  took the stencil path, so a page's clip and paper each needed a
  screen-sized stencil texture every frame, and each filled shape was
  stenciled twice. With a whiteboard on screen this grew the stencil
  textures to 8192² (about 130 MB).
- gpu/internal/metal/metal_darwin.go (shrinkStaging): the staging buffer
  for uploads grows to twice the most one frame has uploaded and was never
  given back; it is now freed when it is over 4× what the last ~2 seconds
  of frames needed.

To upgrade Gio: copy the new release here, reapply these changes, and
bump the version in go.mod.
- gpu/gpu.go (drawLayers): an opacity layer whose op range is out of bounds
  (an unclosed PushOpacity leaves opEnd == 0 with opStart > 0 — e.g. an ops
  list reused while a layer was still open) would index ops[opStart:opEnd]
  and panic ("slice bounds out of range [N:0]"), with the Metal backend then
  reporting "active render pass". Such layers are dropped (parents remapped,
  the atlas re-packed) instead of crashing the window (plan 58).
