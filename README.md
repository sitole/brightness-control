# brightness-control

Hardware brightness control for one external display on Apple Silicon.
Uses DDC/CI to connect the panel to Control Center, System Settings, and brightness keys.
Written in Go with a small C cgo shim.

## How it works

1. Replaces the EDID that macOS reads through the private `IOAVServiceSetVirtualEDIDMode` API. The replacement takes an Apple vendor code (`0x0610`) and an Apple product code from a profile. All other panel data stays, including timings, name, and serial. macOS then provides a native brightness slider and brightness-key controls.
2. macOS re-enumerates the display under the new identity, which gives it a new CoreGraphics display ID. `brightd` follows the panel to the new ID by its serial, so it keeps reaching the right display.
3. macOS tracks brightness but cannot send it to the non-Apple panel. `brightd` reads that value through the private DisplayServices framework. It writes the value to the panel through DDC/CI VCP `0x10`.
4. Sleep, unplugging, and reboot remove the override. `brightd` notices that the panel no longer answers with the Apple vendor code and reapplies the profile built for that panel.

### Rendering and power

The EDID override changes the identity of the same physical monitor. It does
not create a second display for macOS to render.

macOS handles the brightness slider and keys and stores the target brightness.
While mirroring, `brightd` reads that target through DisplayServices about 10
times per second and sends a DDC/CI write when the panel needs a new brightness
value.

Polling overhead has not been measured. Power use can still change if the
override changes the selected refresh rate or HDR behavior.

## Supported panels

Profiles are compiled into the binary and selected by the panel's own vendor and product codes. A panel with no profile is left native: it keeps working, without brightness.

- `10ac-a272-1-xdr.txt` — Dell S2725QC, Pro Display XDR identity. Proven.
- `10ac-a272-2-lcd.txt` — Dell S2725QC, plain Apple panel identity, no timing overrides.
- `10ac-a1ce-1-lcd.txt` — Dell S2722QC, all known product codes, plain Apple panel identity.

Keep the XDR identity to the models it is proven on. On the S2722QC the XDR
identity comes back without brightness control and the picture turns green, both
with the identity alone and with the whole XDR EDID, so that model only gets the
plain identity. Other models get the plain identity as well: it never spoils the
picture, even when macOS grants no brightness control for it.

The profiles built for a panel are tried in file name order. When one does not give the panel a brightness control, it is dropped and the next is tried. When all fail, the override is removed and the panel is left native. A failed panel is remembered until the daemon restarts.

A profile holds an EDID image and a `native` line. By default only the four identity bytes are taken from the image and patched into the panel's own EDID, so the panel keeps its timings, name and serial. A profile with a `full` line is applied as it is, timings included; use that when the panel needs more than an identity.

To add a panel, copy a profile, set the `native` line to the panel's codes, put an identity or a whole EDID in it, and rebuild. `ddcbright identity` prints the codes the panel answers with.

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

- Signed daemon: `~/Library/Application Support/ddcbright/`.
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
ddcbright profiles
ddcbright edid-set <profile|file>
ddcbright edid-clear
ddcbright identity
ddcbright bright
ddcbright bright-set <0..1>
brightd -edid <file>
```

- Controls: `luminance`, `contrast`, `volume`.
- `edid-set` takes a built-in profile name without the `.txt` suffix, such as `10ac-a272-1-xdr`, or a file path. It finds the panel the profile is built for and refuses a mismatch.
- `brightd -edid <file>` uses one profile instead of the built-in ones.
- CLI options go before the command: `-d <index>` selects the display; `--read-wait <ms>` sets the wait before reading a DDC reply.

## Files

- `ddc/shim.c` — DDC transport, EDID override, and DisplayServices probe.
- `ddc/ddc.go` — Go bindings.
- `edid/parse.go` — EDID parsing, validation, and profile headers.
- `edid/patch.go` — identity rewrite and checksum repair.
- `profiles/` — built-in EDID profiles, embedded with `go:embed`.
- `cmd/brightd` — daemon.
- `main.go` — CLI.
- `scripts/` — certificate setup and agent installation.
- `keytap/` — event tap used by `cmd/keyspy`; the daemon no longer needs it.

## Limits

- Uses private, undocumented APIs. A macOS update can break them.
- The override is not persistent by itself. It depends on the daemon.
- Only listed panel models get brightness. Any other display is left untouched.
- A profile is written for one monitor model. A partial profile is patched into the panel's own EDID, so each unit keeps its own serial. A full profile replaces the whole EDID, serial included.
- Controls one display at a time.
- If the override succeeds but the daemon stops, the slider moves but panel brightness does not change.
- On a panel the spoof does not suit, the display can lose signal. The daemon then drops the spoof, remembers that serial, and leaves the panel native, so it keeps working without brightness.

## What the log says

- `applied <profile>` then `luminance N of M` — working.
- `brightness control but no DDC reply` — the override worked, but the panel does not answer DDC/CI. Check `Others → DDC/CI → On` in the monitor menu and the cable.
- `<profile> did not take, dropping it` — macOS gave no brightness control within 10 seconds. The next profile for that panel is tried.
- `no profile for 10ac:xxxx` — the panel has no profile. Send that line to add one.

## Restore

Run `./ddcbright edid-clear` to restore the original EDID on every display, or unplug the display. No display index is needed; `-d <index>` narrows it to one. `brightd` prints the same hint when it is stopped.

## License and credits

DDC transport was ported from [waydabber/m1ddc](https://github.com/waydabber/m1ddc), under the MIT license.
This project also uses the MIT license. See [LICENSE](LICENSE).
