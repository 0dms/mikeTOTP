# Local changes

Copy of `golang.design/x/hotkey` v0.6.1 (MIT, see LICENSE), used through a
`replace` directive in the main `go.mod`. Changes, macOS only:

- `hotkey_darwin.go`: add `ModFn`.
- `hotkey_darwin.m`: match the Fn flag (`flagsMatch`); upstream ignores it.
- `carbon_darwin.m`, `hotkey_darwin.go`: register shortcuts without Fn through
  Carbon, which needs no Accessibility permission. Fn and media keys keep the
  event tap, which does.
- `fn_darwin_test.go`: tests for that matching.

Reapply these when updating the library.
