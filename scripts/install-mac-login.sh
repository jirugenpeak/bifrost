#!/bin/sh
set -eu

repo=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
exe="$repo/bin/bifrost"
if [ ! -x "$exe" ]; then
    printf 'Build bin/bifrost before installing the login item.\n' >&2
    exit 1
fi

label=io.github.jirugenpeak.bifrost
agents="$HOME/Library/LaunchAgents"
logs="$HOME/Library/Logs/Bifrost"
mkdir -p "$agents" "$logs"

plist=$(mktemp "$agents/.$label.XXXXXX")
trap 'rm -f "$plist"' EXIT
plutil -create xml1 "$plist"
plutil -insert Label -string "$label" "$plist"
plutil -insert RunAtLoad -bool true "$plist"
plutil -insert ProgramArguments -xml '<array/>' "$plist"
plutil -insert ProgramArguments.0 -string "$exe" "$plist"
plutil -insert ProgramArguments.1 -string controls "$plist"
plutil -insert StandardOutPath -string "$logs/activity.log" "$plist"
plutil -insert StandardErrorPath -string "$logs/error.log" "$plist"
plutil -lint -s "$plist"
mv -f "$plist" "$agents/$label.plist"
printf 'Bifrost will start at your next Mac login. Logs: %s\n' "$logs"
