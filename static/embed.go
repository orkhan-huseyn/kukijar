// Package static embeds the public assets so the binary is self-contained.
package static

import "embed"

//go:embed css js fonts img katex mermaid
var FS embed.FS
