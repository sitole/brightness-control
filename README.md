# brightness-control

Hardware brightness control for one external display on Apple Silicon.
Uses DDC/CI to connect the panel to Control Center, System Settings, and brightness keys.
Written in Go with a small C cgo shim.

## How it works

1. Replaces the EDID that macOS reads through the private `IOAVServiceSetVirtualEDIDMode` API. The replacement uses Apple's vendor code `0x0610` and the Pro Display XDR product code `0xae42`. It keeps all other panel data, including timings, name, and serial. macOS then provides a native brightness slider and brightness-key controls.
2. macOS tracks brightness but cannot send it to the non-Apple panel. The `brightd` daemon reads that value through the private DisplayServices framework. It writes the value to the panel through DDC/CI VCP `0x10`.
3. Sleep, unplugging, and reboot remove the override. `brightd` notices that the panel no longer answers with the Apple vendor code and reapplies it, using `profiles/dell-s2725qc-as-xdr.txt` as the source of the target identity.

## Requirements

- Apple Silicon and macOS.
- Go 1.23 or later.
- Command Line Tools: `xcode-select --install`.
- An external display that answers DDC/CI.
- Set `Others → DDC/CI → On` in the monitor menu.
- Use a direct USB-C or DisplayPort cable. Hubs, MST, and DisplayLink can silently drop the DDC channel.
- Leave HDR off. HDR content locks the monitor's brightness register.
- No paid Apple Developer account, entitlement, Accessibility grant, or TCC permission is required.

## Build targets

Run these commands from the repository directory:

- `make sign` — build and ad-hoc sign the CLI.
- `make daemon` — build and sign `brightd`.
- `make install` — build and install the daemon as a login agent.
- `make uninstall` — remove the login agent.
- `make restart` — reinstall and restart the agent.
- `make cert` — create the self-signed `ddc-dev` identity for development signing.
- `make dev-sign IDENTITY=ddc-dev` — build and sign the CLI with that identity.

`make install` uses these paths:

- Signed daemon and profile: `~/Library/Application Support/ddcbright/`.
- LaunchAgent: `~/Library/LaunchAgents/com.sitole.ddcbright.plist`.
- Log: `~/Library/Logs/ddcbright.log`.

## Usage

Use `./ddcbright` and `./brightd` from the build directory, or put them on `PATH`.

```text
ddcbright list
ddcbright get <control>
ddcbright max <control>
ddcbright set <control> <value>
ddcbright chg <control> <delta>
ddcbright edid
ddcbright edid-set <file>
ddcbright edid-clear
ddcbright identity
ddcbright bright
ddcbright bright-set <0..1>
brightd -edid <file>
```

- Controls: `luminance`, `contrast`, `volume`.
- CLI options go before the command: `-d <index>` selects the display; `--read-wait <ms>` sets the wait before reading a DDC reply.

## Files

- `ddc/shim.c` — DDC transport, EDID override, and DisplayServices probe.
- `ddc/ddc.go` — Go bindings.
- `edid/parse.go` — EDID file validation.
- `edid/patch.go` — identity rewrite and checksum repair.
- `profiles/` — EDID profiles: `dell-s2725qc-as-xdr.txt` (XDR identity) and `dell-as-color-lcd.txt` (plain Apple panel identity, no timing overrides).
- `cmd/brightd` — daemon.
- `main.go` — CLI.
- `scripts/` — certificate setup and agent installation.
- `keytap/` — event tap used by `cmd/keyspy`; the daemon no longer needs it.

## Limits

- Uses private, undocumented APIs. A macOS update can break them.
- The override is not persistent by itself. It depends on the daemon.
- A profile is written for one monitor model. The identity is taken from it, but the image is rebuilt from the panel on every apply, so each unit keeps its own serial.
- Controls one display at a time.
- If the override succeeds but the daemon stops, the slider moves but panel brightness does not change.
- On a panel the spoof does not suit, the display can lose signal. The daemon then drops the spoof, remembers that serial, and leaves the panel native, so it keeps working without brightness.

## Restore

Run `./ddcbright -d <index> edid-clear` to restore the original EDID, or unplug the display. `ddcbright list` shows the index.

## License and credits

DDC transport was ported from [waydabber/m1ddc](https://github.com/waydabber/m1ddc), under the MIT license.
This project also uses the MIT license. See [LICENSE](LICENSE).
