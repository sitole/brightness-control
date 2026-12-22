# brightness-control

Hardware brightness control for one external display on Apple Silicon.
Uses DDC/CI to connect the panel to Control Center, System Settings, and brightness keys.
Written in Go with a small C cgo shim.

## How it works

```mermaid
sequenceDiagram
    participant D as brightd
    participant M as macOS
    participant P as Physical monitor

    D->>P: Read EDID (monitor identity and capabilities)
    D->>M: Apply an Apple display identity
    M->>M: Re-detect the same monitor and enable native brightness controls
    D->>M: Find the monitor under its new display ID
    D->>P: Read current and maximum hardware brightness
    Note over M: Control Center, System Settings, or keys change the target
    loop About every 100 ms
        D->>M: Read target via DisplayServices
        opt Rounded hardware level differs from the last known level
            D->>P: Set hardware brightness via DDC/CI (VCP 0x10)
        end
    end
```

`brightd` uses the private `IOAVServiceSetVirtualEDIDMode` API to override
what macOS reads. The bundled profiles replace the four vendor and product
bytes with an Apple identity (`0x0610` plus a product code) and fix the EDID
checksum. The monitor keeps its timings, name, and serial. macOS assigns a new
CoreGraphics display ID; `brightd` uses the panel's serial to find it again.

macOS owns the slider and brightness keys. `brightd` reads the target from
the private DisplayServices framework, multiplies it by the monitor's
reported maximum, and rounds to the nearest hardware level. For example,
`0.62` becomes `62` on a monitor with a maximum of `100`. No keyboard hook
or Accessibility grant is needed.

If the override is lost after sleep, unplugging, or reboot, `brightd`
reapplies the panel's profile when it finds the display again.

### Runtime cost

One background process controls one external display. The EDID override
changes the identity of the same physical monitor, so there is no extra
display or rendering pass.

| State | Work |
| --- | --- |
| Brightness unchanged | About 10 local macOS brightness checks per second. No DDC traffic in the steady-state loop. |
| Brightness changing | DDC/CI writes only when the rounded hardware level differs from the last known level. Several slider positions can map to the same level. |
| Connecting or waking | The daemon may reapply the override and wait for macOS to publish the display again. A failed override is cleared before trying the next profile. |

CPU, memory, and battery impact have not been measured. The Apple identity
can still change the refresh rate or HDR behavior macOS selects, which can
affect power use.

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
- An external display that answers DDC/CI.
- Set `Others → DDC/CI → On` in the monitor menu.
- Use a direct USB-C or DisplayPort cable. Hubs, MST, and DisplayLink can silently drop the DDC channel.
- Leave HDR off. HDR content locks the monitor's brightness register.
- No paid Apple Developer account, entitlement, Accessibility grant, or TCC permission is required.

## Install from a release

Download `brightness-control-darwin-arm64.tar.gz` and its `.sha256` file from
[GitHub Releases](https://github.com/sitole/brightness-control/releases). In
the download directory, run:

```sh
shasum -a 256 -c brightness-control-darwin-arm64.tar.gz.sha256 &&
  tar -xzf brightness-control-darwin-arm64.tar.gz &&
  cd brightness-control-darwin-arm64 &&
  bash scripts/install-agent.sh
```

The archive includes `./ddcbright` for manual commands. To uninstall the agent,
run `bash scripts/uninstall-agent.sh` from the unpacked directory.

An ad-hoc signature is enough for a locally built `brightd` to run as a login
agent. Release binaries have the same kind of signature, but they are not
notarized. If Gatekeeper blocks the downloaded `brightd`, build from source
below. Developer ID signing and notarization for distribution require a paid
Apple Developer Program membership.

## Build targets

Building from source requires Go 1.23 or later and the macOS Command Line Tools
(`xcode-select --install`). Run these commands from the repository directory:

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

## Publish a release

After testing on a supported monitor, tag a commit on `main` and push the tag:

```sh
git tag v0.1.0
git push origin v0.1.0
```

The workflow builds on Apple Silicon, runs the tests, verifies both binaries,
and publishes the archive and checksum. Pull requests run the same build
without publishing a release.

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
