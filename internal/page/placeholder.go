//go:build !page

package page

import (
	"embed"
	"io/fs"
)

//go:embed placeholder
var files embed.FS

const Built = false

func Files() (fs.FS, error) {
	return fs.Sub(files, "placeholder")
}
