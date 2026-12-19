#!/usr/bin/env bash
# changes.sh tells which of CI's phone and native jobs the files changed
# between two commits reach, as key=true or key=false lines:
#
#   docs_only      whether they are all documentation, which no job builds
#                  or tests: true only when every file is known to be
#   mobile         the iOS and Android apps (examples/counter-native)
#   phone_modules  the native module round trip on the simulator and the
#                  emulator, and ui/video's tests on the simulator
#   native         the native libraries and modules built from their
#                  Swift, Rust and Zig on desktops
#
# What a job builds is found with go list, for the platforms it builds
# for: a change reaches it when it is a source the go command compiles (Go,
# assembly, cgo's C) in the directory of a package of the module that the
# job compiles, or a file that package embeds, or under the directories of
# the job's other sources (hosts, plugins' Swift and Kotlin, modules,
# testdata). Anything this script cannot tell, as a failed go list
# or a change of CI itself, the module's dependencies or the Go version,
# runs every job.
#
#   .github/actions/changes.sh <base> <head>
set -uo pipefail

keys=(mobile phone_modules native)
all() {
	for k in "${keys[@]}"; do echo "$k=$1"; done
	exit 0
}

# Without renames, which would name only the new path of a file moved.
files=$(git diff --name-only --no-renames "$1" "$2") || all true
echo "Changed files:" >&2
echo "$files" >&2
if [ -z "$files" ] || grep -qE '^(\.github/|go\.(mod|sum|work)$)' <<<"$files"; then
	all true
fi

# The guides, the Markdown at the root, the READMEs and the license. Not
# every .md file: the CLI embeds its guides for agents and the template's
# files, and tests read some.
if ! grep -qvE '^(docs|docs-zh)/.*\.md$|^[^/]+\.md$|^(benchmarks|examples|packages|plugins|website)/(.*/)?README\.md$|^LICENSE$' <<<"$files"; then
	echo "docs_only=true"
	all false
fi
echo "docs_only=false"

module=$(go list -m) || all true
root=$(pwd -P)
# inputs lists the module's files that the packages given reach, for the
# platform of GOOS and GOARCH: D:<directory of a package> (. for the root)
# and F:<file it embeds>.
inputs() {
	go list -e -deps -f '{{if and .Module (eq .Module.Path "'"$module"'")}}D:{{.Dir}}{{range .EmbedFiles}}{{"\n"}}F:{{$.Dir}}/{{.}}{{end}}{{end}}' "$@" |
		sed -e "s#^\([DF]\):$root/#\1:#" -e "s#^D:$root\$#D:.#"
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
{
	for os in ios android; do
		GOOS=$os GOARCH=arm64 CGO_ENABLED=1 inputs ./examples/counter-native
	done
	for os in darwin linux windows; do
		GOOS=$os GOARCH=amd64 inputs ./cmd/mygo
	done
} >"$tmp/mobile" || all true
{
	GOOS=ios GOARCH=arm64 CGO_ENABLED=1 inputs ./native/internal/roundtrip/app
	GOOS=ios GOARCH=arm64 CGO_ENABLED=1 inputs -test ./ui/video
	GOOS=android GOARCH=amd64 CGO_ENABLED=1 inputs ./native/internal/roundtrip/app
	for os in darwin linux; do
		GOOS=$os GOARCH=amd64 inputs ./cmd/mygo
	done
} >"$tmp/phone_modules" || all true
{
	for os in darwin linux windows; do
		GOOS=$os GOARCH=amd64 inputs -test ./native/... ./examples/rust-native/... ./examples/native-module/... ./internal/nativegen ./cmd/mygo
	done
} >"$tmp/native" || all true
for k in "${keys[@]}"; do
	# A set with nothing of the module in it is go list failing quietly.
	grep -q '^D:examples/\|^D:native\|^D:cmd/mygo$' "$tmp/$k" || all true
done

# other gives the sources of job $1 that are not Go packages', as a regular
# expression. The Android job lints every plugin's Kotlin, which mygo build
# puts in the host.
other() {
	case $1 in
	mobile) echo '^(internal/mobile/|plugins/[^/]+/(android|ios)/|plugins/[^/]+/mygo-plugin\.json$|examples/counter-native/)' ;;
	phone_modules) echo '^(internal/mobile/|native/|internal/nativegen/|internal/nativelib/|plugins/sqlite/|ui/video/)' ;;
	native) echo '^(native/|internal/nativegen/|internal/nativelib/|examples/rust-native/|examples/native-module/)' ;;
	esac
}

# What the go command reads in a package's directory, but for embedded
# files.
compiled='\.(go|s|S|sx|c|cc|cpp|cxx|h|hh|hpp|hxx|m|mm|f|F|for|f90|swig|swigcxx|syso)$'

for k in "${keys[@]}"; do
	re=$(other "$k")
	hit=
	while IFS= read -r f; do
		d=$(dirname "$f")
		if grep -qE "$re" <<<"$f" || grep -Fxq -e "F:$f" "$tmp/$k" ||
			{ grep -qE "$compiled" <<<"$f" && grep -Fxq -e "D:$d" "$tmp/$k"; }; then
			hit=$f
			break
		fi
	done <<<"$files"
	if [ -n "$hit" ]; then
		echo "$k: runs, for $hit" >&2
		echo "$k=true"
	else
		echo "$k: no change reaches it" >&2
		echo "$k=false"
	fi
done
