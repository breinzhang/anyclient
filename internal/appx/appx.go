// Package appx provides safe access to the Wails application instance so
// services can emit events even when the app has not been initialised (unit
// tests).
package appx

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// App returns the running application or nil.
func App() *application.App {
	defer func() { _ = recover() }() // application.Get() panics before init
	return application.Get()
}

// Emit sends a named event to the frontend; a no-op without a running app.
func Emit(name string, data ...any) {
	if app := App(); app != nil {
		app.Event.Emit(name, data...)
	}
}
