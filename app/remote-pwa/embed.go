package remotepwa

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// DistFS returns the embedded remote-pwa production build filesystem.
func DistFS() (fs.FS, error) {
	return fs.Sub(distFS, "dist")
}
