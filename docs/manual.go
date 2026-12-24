// Package docs embeds the in-product manual markdown files so they are shipped
// inside the single binary and can be served by the API offline.
package docs

import (
	"embed"
	"io/fs"
)

//go:embed manual/*.md
var manualFS embed.FS

// ManualFS returns the embedded manual directory (files named <slug>.md).
func ManualFS() fs.FS {
	sub, err := fs.Sub(manualFS, "manual")
	if err != nil {
		panic(err)
	}
	return sub
}
