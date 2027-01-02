// Package resources exposes the files shipped beside the MothX Native app.
package resources

import _ "embed"

// IconPNG is the MothX Native app icon, a square PNG of the full-colour brand
// mark on a white rounded tile, used for the Dock, taskbar, window and
// task-completion notifications.
//
//go:embed icon.png
var IconPNG []byte
