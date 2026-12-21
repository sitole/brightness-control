#!/bin/sh
# Remove the login agent and the installed copy.
set -e

label=com.sitole.ddcbright
dir="$HOME/Library/Application Support/ddcbright"
plist="$HOME/Library/LaunchAgents/$label.plist"

launchctl bootout "gui/$UID/$label" 2>/dev/null || true
i=0
while launchctl print "gui/$UID/$label" >/dev/null 2>&1; do
	i=$((i + 1))
	[ "$i" -ge 20 ] && break
	sleep 0.25
done
rm -f "$plist"
rm -rf "$dir"
echo "removed $label"
