module miketotp

go 1.25.0

require (
	fyne.io/systray v1.12.2
	github.com/gofrs/flock v0.12.1
	github.com/zalando/go-keyring v0.2.9
	golang.design/x/clipboard v0.11.0
	golang.design/x/hotkey v0.6.1
	golang.org/x/term v0.35.0
)

require (
	github.com/godbus/dbus/v5 v5.2.2
	github.com/jezek/xgb v1.1.1
	github.com/makiuchi-d/gozxing v0.1.1
	golang.org/x/sys v0.36.0
)

require (
	github.com/danieljoos/wincred v1.2.3 // indirect
	github.com/ebitengine/purego v0.10.1 // indirect
	golang.design/x/x11 v0.2.0 // indirect
	golang.org/x/exp/shiny v0.0.0-20250606033433-dcc06ee1d476 // indirect
	golang.org/x/image v0.28.0 // indirect
	golang.org/x/mobile v0.0.0-20250606033058-a2a15c67f36f // indirect
	golang.org/x/text v0.26.0 // indirect
	golang.org/x/xerrors v0.0.0-20200804184101-5ec99f83aff1 // indirect
)

replace golang.design/x/hotkey => ./third_party/hotkey

replace fyne.io/systray => ./third_party/systray
