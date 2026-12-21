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
# Replace the binary by rename: the running process keeps its own copy of the
# old file, so it cannot be pulled out from under it.
cp ./brightd "$dir/brightd.new"
chmod +x "$dir/brightd.new"
mv "$dir/brightd.new" "$dir/brightd"
rm -f "$dir/edid.txt"

# Unload the running job and wait until launchd has let the label go. Bootstrap
# fails with EIO while the old job is still unloading.
launchctl bootout "gui/$UID/$label" 2>/dev/null || true
i=0
while launchctl print "gui/$UID/$label" >/dev/null 2>&1; do
	i=$((i + 1))
	[ "$i" -ge 20 ] && break
	sleep 0.25
done
: > "$log"

cat > "$plist.new" <<EOF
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
mv "$plist.new" "$plist"

tries=0
until launchctl bootstrap "gui/$UID" "$plist" 2>/dev/null; do
	tries=$((tries + 1))
	if [ "$tries" -ge 3 ]; then
		launchctl load -w "$plist" 2>/dev/null && break
		echo "could not load $label"
		echo "state: launchctl print gui/$UID/$label"
		exit 1
	fi
	sleep 1
done

echo "installed $label"
echo "logs: $log"
echo
echo "uses the profiles built into the binary"
tail -n 3 "$log" 2>/dev/null || true
