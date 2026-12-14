// Package tracker embeds the built browser script, so the ingest binary
// serves the exact bundle the size budget checked.
package tracker

import _ "embed"

//go:embed dist/spur.js
var Script []byte
