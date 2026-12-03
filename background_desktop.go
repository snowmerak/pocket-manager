//go:build !server && (windows || (linux && !android))

package main

import (
	"context"
	_ "embed"
	"runtime"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed frontend/public/pocket-manager-icon.png
var trayIcon []byte

const trayLabelsEvent = "pocket-manager:tray-labels"

type trayLabels struct {
	Open string `json:"open"`
	Quit string `json:"quit"`
}

func configureBackgroundWindow(app *application.App, window application.Window) {
	tray := app.SystemTray.New().SetIcon(trayIcon)
	tray.SetLabel(appName)
	tray.SetTooltip(appName)

	show := func() {
		window.Show()
		if window.IsMinimised() {
			window.UnMinimise()
		}
		window.Focus()
	}
	tray.OnClick(show)

	updateMenu := func(labels trayLabels) {
		menu := app.NewMenu()
		menu.Add(labels.Open).OnClick(func(*application.Context) { show() })
		menu.AddSeparator()
		menu.Add(labels.Quit).OnClick(func(*application.Context) { app.Quit() })
		tray.SetMenu(menu)
	}
	updateMenu(trayLabels{Open: "Open window", Quit: "Quit Pocket Manager"})

	application.RegisterEvent[trayLabels](trayLabelsEvent)
	app.Event.On(trayLabelsEvent, func(event *application.CustomEvent) {
		labels, ok := event.Data.(trayLabels)
		if !ok || labels.Open == "" || labels.Quit == "" {
			return
		}
		application.InvokeAsync(func() {
			if app.Context().Err() == nil {
				updateMenu(labels)
			}
		})
	})

	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		// Wails cancels the app context before closing its windows on shutdown.
		if app.Context().Err() != nil || !hasTrayHost(app.Context()) {
			return
		}
		event.Cancel()
		window.Hide()
	})
}

func hasTrayHost(ctx context.Context) bool {
	if runtime.GOOS == "windows" {
		return true
	}

	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()

	const watcher = "org.kde.StatusNotifierWatcher"
	var property dbus.Variant
	err = conn.Object(watcher, "/StatusNotifierWatcher").
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, watcher, "IsStatusNotifierHostRegistered").
		Store(&property)
	registered, _ := property.Value().(bool)
	return err == nil && registered
}
