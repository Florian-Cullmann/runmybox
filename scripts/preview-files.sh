#!/bin/bash
# Generate disposable inputs for the signed-in File Manager review on macOS.
set -euo pipefail
samples=$(mktemp -d /tmp/runmybox-previews.XXXXXXXX)
cp ui/src/desktop/lake.webp "$samples/Lake.webp"
cd "$samples"

printf 'Lake survey\n\nNorth pier · 08:15\nWater temperature 17 °C\n' > Notes.txt
printf 'Station,Depth (m)\nNorth pier,4\nSouth pier,6\n' > Depth.csv
printf 'Lake survey\n\nNorth pier\nDepth 4 m\n\fLake survey\n\nSouth pier\nDepth 6 m\n' |
  cupsfilter -i text/plain -m application/pdf -o cpi=5 -o lpi=3 -t Survey -U review - > Survey.pdf

ffmpeg -v error -i Lake.webp -vf scale=480:-2 -frames:v 1 Lake.png
ffmpeg -v error -i Lake.png -frames:v 1 Lake.jpg
ffmpeg -v error -f lavfi -i sine=frequency=440:duration=4 -c:a pcm_s16le Tone.wav
ffmpeg -v error -i Tone.wav -c:a libmp3lame Tone.mp3
ffmpeg -v error -f lavfi -i testsrc2=size=480x270:rate=24:duration=4 -i Tone.wav \
  -c:v libx264 -pix_fmt yuv420p -c:a aac -movflags +faststart Pattern.mp4
printf '<p>Unsupported preview</p>\n' > Sample.html
printf 'Invalid media\n' > Broken.mp4
printf '%s\n' "$samples"
