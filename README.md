# ddcbright

DDC/CI brightness control for external displays on Apple Silicon, in Go.

Status: phase A. The DDC transport works as a CLI. The Control Center brightness
device and the key layer are not built yet.

## Build

Needs Apple Silicon, macOS, and the Command Line Tools (`xcode-select --install`).

```
make sign
./ddcbright list
```

`make sign` ad-hoc signs the binary. For development use a self-signed
certificate instead, otherwise macOS drops the permission grant on every
rebuild:

1. Keychain Access → Certificate Assistant → Create a Certificate, type
   *Code Signing*, name `ddc-dev`.
2. `make dev-sign IDENTITY=ddc-dev`

## Usage

```
ddcbright list                     # external displays that answer DDC/CI
ddcbright get luminance            # current brightness
ddcbright set luminance 40
ddcbright chg luminance -5
ddcbright -d 3 get luminance       # target a specific display
ddcbright --read-wait 80 get luminance
```

Run from the terminal; no permission is needed for any of it.

## Preconditions

- `Others → DDC/CI → On` in the monitor's own menu.
- Direct USB-C or DisplayPort cable. Hubs, MST and DisplayLink adapters drop the
  DDC channel silently.
- HDR content locks the monitor's brightness register. Leave HDR off.

## How it works

`ddc/shim.c` enumerates `DCPAVServiceProxy` registry services, keeps the
external ones, identifies each by the EDID read over I2C at 0x50, and talks
DDC/CI `Get VCP Feature` / `Set VCP Feature` to it through
`IOAVServiceReadI2C` / `IOAVServiceWriteI2C`. The Go side is the CLI.

Ported from [waydabber/m1ddc](https://github.com/waydabber/m1ddc) (MIT), see
LICENSE.
