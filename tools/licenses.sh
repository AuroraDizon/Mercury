#!/bin/sh
# Collects every bundled license into web/licenses.txt (shown in Settings)
out=web/licenses.txt; cat LICENSE > $out
add(){ printf '\n\n======== %s ========\n\n' "$1" >> $out; cat "$2" >> $out; }
add "xterm.js and its addons" web/vendor/LICENSE.txt
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . | sort -u | while read p d; do for f in "$d"/LICENSE* "$d"/NOTICE*; do [ -f "$f" ] && add "$p" "$f"; done; done
add "Go" "$(go env GOROOT)/LICENSE"
add "Fonts" web/fonts/LICENSES.txt; add "SIL Open Font License" web/fonts/OFL.txt
