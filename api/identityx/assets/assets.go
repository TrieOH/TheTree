// Package assets embeds the built-in email templates into the binary.
package assets

import (
	"embed"

	"github.com/TrieOH/ts/kit/email"
)

//go:embed emails/*.html
var files embed.FS

// Emails renders the emails only IdentityX writes. A broken template fails
// the boot, not the first send.
var Emails = email.NewRenderer(files, "emails/*.html")

// EmailSource is a built-in template as it is written, for the kinds a project
// may override: its override, or this, is rendered at send time.
func EmailSource(name string) string {
	src, err := files.ReadFile("emails/" + name)
	if err != nil {
		panic(err) // the name is one of ours
	}
	return string(src)
}
