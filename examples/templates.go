// Package examples embeds the local model templates published by presetgen.
package examples

import "embed"

// Templates contains manifests for users who supply their own weights.
//
//go:embed chroma.json z-image*.json hunyuan-video-*.json minimax-h3-*2va.json wan-*.json
var Templates embed.FS

// Mobile holds starter manifests bundled without model weights.
//
//go:embed mobile/*.json
var Mobile embed.FS
