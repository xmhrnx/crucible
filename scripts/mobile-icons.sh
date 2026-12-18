#!/usr/bin/env bash
# Render the vector mark on full-bleed Apple and adaptive Android canvases.
set -euo pipefail
cd "$(dirname "$0")/../assets/mobile"
rsvg-convert -w 808 -h 808 --page-width 1024 --page-height 1024 --left 108 --top 108 -b '#1b1512' mark.svg > ios.png
rsvg-convert -w 432 -h 432 mark.svg > launch.png
adaptive() {
  rsvg-convert -w 286 -h 286 --page-width 432 --page-height 432 --left 73 --top 73
}
adaptive < mark.svg > foreground.png
sed -E 's/fill="[^"]+"/fill="white"/g' mark.svg | adaptive > monochrome.png
