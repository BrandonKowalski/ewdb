# Bundled tools

`ewdbd` carries six tools that give Android commands a Linux meaning: `getprop`, `logcat`, `bugreportz`, `input`,
`screencap` and `dumpsys`. They are in the same binary. Run one as `ewdbd NAME`, or through a link named `NAME` or
`ewdb-NAME`.

`adb shell logcat` only reaches a tool if the config maps it under `[commands]` (see [config.md](config.md#commands))
or a link named after it is on `PATH`. BaseOS installs `ewdb-NAME` links in `/usr/bin` and maps the names; see its
[build-rootfs.sh](https://github.com/pvaibhav/BaseOS/blob/main/build/scripts/build-rootfs.sh).

The tools work without the daemon, for example over SSH. They read the config named by `EWDB_CONFIG`, which the daemon
sets, or `/etc/ewdbd.conf`.

## getprop

```
getprop [NAME [DEFAULT]]
```

With no arguments, lists every property. With a name, prints its value, or DEFAULT, or an empty line. Properties are
the product name, model and device from `[device]`, `ro.product.cpu.abi`, `ro.serialno` from `serial_file`, and
everything in `[props]`. Read-only.

## logcat

```
logcat [-d] [-c] [-t N] [-T N] [TAG[:PRIORITY]...]
```

Follows the file named in `[logcat]` (default `/var/log/messages`). `-d` prints what is there and exits. `-t N` prints
the last N lines and exits, `-T N` starts N lines back and keeps following. `-c` clears the file. Tags keep only
lines from those programs; `*:S` and priorities are accepted and ignored. Other options are ignored.

If the file doesn't exist, `logcat` shows the kernel log from `/dev/kmsg` instead, and `-c` leaves it alone.

## bugreportz

```
bugreportz [-p] [-v]
```

Runs every command in `[bugreport]`, writes their output into a zip, and prints `OK:PATH`, or `FAIL:REASON` on
failure. `-p` adds `PROGRESS:` lines. `-v` prints the protocol version. This is what `adb bugreport` calls; the host
pulls the zip.

## input

```
input [SOURCE] tap X Y
input [SOURCE] swipe X1 Y1 X2 Y2 [MS]
input [SOURCE] keyevent KEY...
input [SOURCE] text STRING
input --serve
```

`tap`, `swipe` and `keyevent` write events straight into the real `/dev/input/event*` devices, so the frontend sees
real presses. `tap` and `swipe` use the touch screen named by `touch` in `[input]`, in its raw coordinates.
`keyevent` uses the mapping in `[keys]` (see [buttons.md](buttons.md)). It checks the whole list before it presses
anything, so one unknown name means nothing is pressed.

`text` types through a virtual keyboard that `input --serve` owns. Start `input --serve` at boot if you want `text`.

SOURCE (`keyboard`, `touchscreen`, `gamepad`, `dpad`, `touchpad`) is accepted for compatibility and changes nothing.

## screencap

```
screencap [-p] [-d NAME|INDEX] [--screens name=CONNECTOR,...] [FILE]
```

Reads the screens through DRM and stacks the lit ones top to bottom, or falls back to `/dev/fb0`. Output is raw
(width, height, format 1, then RGBA pixels) unless `-p` is given or FILE ends in `.png`.

`--screens` names connectors in order, for example `--screens top=DSI-2,bottom=DSI-1` on the RG DS Plus. `-d` picks one
screen by that name or by index.

`adb exec-out screencap -p > shot.png` takes a PNG on the host.

## dumpsys

```
dumpsys battery
dumpsys -l
```

`battery` prints the charge level, status and power source in Android's format, read from `/sys/class/power_supply`.
Lines the device has no value for are left out. Without a battery it prints `present: false`. Batteries in connected
controllers are ignored.

`-l` lists the services, which is only `battery`. Any other service prints `not available on this device` and exits 1.
