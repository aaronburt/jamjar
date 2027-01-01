//go:build page

package page

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

const Built = true

func Files() (fs.FS, error) {
	return fs.Sub(files, "dist")
}
