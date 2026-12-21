#!/bin/sh
# Install brightd as a login agent. The binary is copied out of the build tree so
# a rebuild in place cannot leave a running process pointing at a replaced file.
set -e

label=com.sitole.ddcbright
dir="$HOME/Library/Application Support/ddcbright"
plist="$HOME/Library/LaunchAgents/$label.plist"
log="$HOME/Library/Logs/ddcbright.log"

test -x ./brightd || { echo 'no ./brightd, run make daemon first'; exit 1; }

mkdir -p "$dir" "$HOME/Library/LaunchAgents" "$HOME/Library/Logs"
cp ./brightd "$dir/brightd"
: > "$log"

launchctl bootout "gui/$UID/$label" 2>/dev/null || true

cat > "$plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>$label</string>
	<key>ProgramArguments</key>
	<array>
		<string>$dir/brightd</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ProcessType</key>
	<string>Interactive</string>
	<key>StandardOutPath</key>
	<string>$log</string>
	<key>StandardErrorPath</key>
	<string>$log</string>
</dict>
</plist>
EOF

launchctl bootstrap "gui/$UID" "$plist"

echo "installed $label"
echo "logs: $log"
echo
echo "grant accessibility to this exact path, once:"
echo "  $dir/brightd"
echo
echo "grants do not carry over from the build tree, the path differs"
tail -n 3 "$log" 2>/dev/null || true
