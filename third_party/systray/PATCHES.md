# Local changes

Copy of `fyne.io/systray` v1.12.2 (Apache-2.0, see LICENSE) without its example,
used through a `replace` directive in the main `go.mod`. Change, Windows only:

- `systray_windows.go`: keep one bitmap per menu icon file (`loadBitmapFrom`).
  Upstream creates one on every `SetIcon` and never frees it, so icons that change
  every second would use up the graphics handles of the process.

Reapply this when updating the library.
