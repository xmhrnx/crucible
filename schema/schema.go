// Package schema embeds the manifest JSON Schema so the binary validates
// manifests without reading anything from disk.
package schema

import _ "embed"

// Manifest is manifest.schema.json.
//
//go:embed manifest.schema.json
var Manifest []byte
