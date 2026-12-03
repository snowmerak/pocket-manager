//go:build server || (!windows && (!linux || android))

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func configureBackgroundWindow(_ *application.App, _ application.Window) {}
