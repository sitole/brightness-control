#!/bin/sh
# Remove the login agent and the installed copy.
set -e

label=com.sitole.ddcbright
dir="$HOME/Library/Application Support/ddcbright"
plist="$HOME/Library/LaunchAgents/$label.plist"

launchctl bootout "gui/$UID/$label" 2>/dev/null || true
rm -f "$plist"
rm -rf "$dir"
echo "removed $label"
