#!/usr/bin/env bash
# Regenerate the notices that MyGo ships beside the Windows executable and
# in Contents/Resources on macOS. Run from the repository root.
set -euo pipefail
export LC_ALL=C CGO_ENABLED=0
format='{{if and .Module .Module.Version}}{{.Module.Path}}@{{.Module.Version}}{{"\t"}}{{.Module.Dir}}{{end}}'
modules=$(
    for platform in darwin/arm64 darwin/amd64 windows/amd64 windows/arm64; do
        GOOS=$(dirname "$platform") GOARCH=$(basename "$platform") \
            go list -buildvcs=false -tags mygo_nowebview -deps -f "$format" ./cmd/tokendock || exit 1
    done | sed '/^$/d' | sort -u
)
goroot=$(go env GOROOT)

notice() {
    printf '\n============================================================\n%s\n\n' "$1"
    cat "$2"
    printf '\n'
}

{
    printf 'TokenDock | Third-party software notices\n'
    printf 'This collection includes the upstream notices supplied with the listed modules.\n'
    notice 'Third-party application icons' internal/desktop/icons/NOTICE.txt
    notice "Go $(go env GOVERSION) / LICENSE" "$goroot/LICENSE"
    notice 'Go / PATENTS' "$goroot/PATENTS"
    while IFS=$'\t' read -r name dir; do
        test -f "$dir/LICENSE"
        for file in "$dir"/LICENSE* "$dir/NOTICE" "$dir/internal/snapref/LICENSE" "$dir/harfbuzz/LICENSE" "$dir/internal/shader/LICENSE"; do
            if test -f "$file"; then
                label=${file#"$dir"/}
                notice "$name / $label" "$file"
            fi
        done
    done <<< "$modules"
} | awk '{sub(/[[:space:]]+$/, "")} NF {while (blank>0) {print ""; blank--}; print; next} {blank++}' > resources/THIRD_PARTY_NOTICES.txt
