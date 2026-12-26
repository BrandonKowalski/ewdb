# Config

`ewdbd` reads one INI file. By default that is `/etc/ewdbd.conf`; `ewdbd -c PATH` reads another.

If the file is missing or doesn't parse, `ewdbd` logs why and runs on the defaults below. Keys it doesn't know are
ignored.

If `<state>/ewdbd.conf` exists and parses, it replaces the main file (`state` is set in `[device]`). This is for
read-only root filesystems: ship a config in the image and let people override it on a writable partition. BaseOS
does this with `state = /data/ewdb`.

The bundled tools read the same file. `ewdbd` passes its path to them in `EWDB_CONFIG`; run by hand, they read
`EWDB_CONFIG` or `/etc/ewdbd.conf`.

A complete, tested config: [examples/trimui-brick-stock/ewdbd.conf](examples/trimui-brick-stock/ewdbd.conf).

## Command line

| Flag | Default | Meaning |
| --- | --- | --- |
| `-c PATH` | `/etc/ewdbd.conf` | The config file. |
| `-launchers DIR` | `/run/ewdbd/bin` | Where `ewdbd` writes the small scripts that put `[commands]` on the shell's `PATH`. It must be writable. If it can't be created, `ewdbd` logs `running without launchers` and no mapping works. |
| `-version` | | Prints the version and the commit it was built from, then exits. |

`ewdbd` logs to stderr, prefixed `ewdbd:`. Config warnings are logged at startup.

## Format

```ini
[device]
model = TrimUI Brick

[commands]
logcat = ewdbd logcat
```

Sections in brackets, `key = value` lines, and comment lines starting with `#` or `;`. Spaces around keys and values
are trimmed. A line that is neither a section nor `key = value` is an error, and the whole file falls back to defaults.

## [device]

| Key | Default | Meaning |
| --- | --- | --- |
| `name` | `linux` | `ro.product.name`, shown by `adb devices -l` as `product:`. |
| `model` | `Linux handheld` | `ro.product.model`, shown as `model:`. |
| `device` | `handheld` | `ro.product.device`, shown as `device:`. Also used in bugreport file names. |
| `name_command`, `model_command`, `device_command` | | A shell command whose first line of output replaces the value. It must exit 0 within 2 s with a non-empty line, or the fixed value stays. For images that run on more than one device. |
| `state` | `/var/lib/ewdb` | A writable directory. See the override above. |
| `usb` | `auto` | `ffs:DIR` for a FunctionFS mount, `android:PATH` for the old `f_adb` device, or `auto`, which tries `/dev/usb-ffs/adb` and then `/dev/android_adb`. |
| `serial_file` | | A file whose first line is `ro.serialno`. Usually the gadget's `strings/0x409/serialnumber`. |
| `shell` | `/bin/sh` | The shell for `adb shell`, `exec:` and mapped commands. |
| `maxdata` | `32768` | The largest adb payload the host may send, from 4096 to 1048576. Each payload is one USB request. Out of range values are ignored with a warning. |
| `keep_bus` | `false` | `true` when the gadget carries more than adb, such as a network or storage. Without it, `ewdbd` takes the whole gadget off the bus when a host goes quiet, so the host starts over. See [integrating.md](integrating.md#composite-gadgets). |

## [props]

Extra `getprop` values, one per line, such as `ro.product.manufacturer = TrimUI`. They override the built-in ones.

Host tools ask for `ro.build.version.release`, `ro.build.version.sdk` and `ro.product.manufacturer`, so set those.
`ro.product.cpu.abi` and `ro.serialno` (from `serial_file`) are built in.

## [commands]

Maps a command name to shell text. Whatever the caller passes is appended.

```ini
[commands]
getprop = ewdbd getprop
logcat = ewdbd logcat
input = ewdbd input
screencap = ewdbd screencap
bugreportz = ewdbd bugreportz
dumpsys = ewdbd dumpsys
```

Map the bundled tools like this, or put links named after them on `PATH`. These Android commands otherwise print
`NAME: not available on this device` and exit 127: `am`, `pm`, `monkey`, `content`, `ime`, `uiautomator`, `run-as`,
`cmd`, `settings`, `svc`, `wm`, `dumpsys`, `setprop`, `screenrecord`, `logcat`, `getprop`, `input`, `screencap`,
`bugreportz`.

Daemon actions use dotted names in the same section: `reboot`, `reboot.ARG` (`reboot.bootloader`, `reboot.recovery`,
and so on), `remount` and `root`. They are killed after 30 s. The output of `remount` and `root` goes to the host;
`reboot` closes the connection first.

Without a mapping, `reboot` runs the system's `reboot`. `reboot ARG` stops all processes, remounts disks read-only and
asks the kernel to restart with ARG. `root` says it is already root when it is. `remount` says it is not available.

## [logcat]

| Key | Default | Meaning |
| --- | --- | --- |
| `file` | `/var/log/messages` | The log `logcat` reads. If it doesn't exist, `logcat` shows the kernel log instead. |

## [bugreport]

| Key | Default | Meaning |
| --- | --- | --- |
| `dir` | `/tmp` | Where the zip is written. |

Every other key is a command. Its output goes into the zip as `KEY.txt`. Each command gets 30 s. To change that, set
`EWDB_BUGREPORT_TIMEOUT` to a Go duration in the mapping itself, because `adb bugreport` runs with a clean environment:

```ini
[commands]
bugreportz = env EWDB_BUGREPORT_TIMEOUT=60s ewdbd bugreportz
```

```ini
[bugreport]
dmesg = dmesg
input = cat /proc/bus/input/devices
```

## [input]

| Key | Default | Meaning |
| --- | --- | --- |
| `touch` | | The touch screen's input device name. `tap` and `swipe` use its raw coordinates. |
| `socket` | `/run/ewdb/input.sock` | Where `input --serve` listens for `input text`. |

## [keys]

Maps an Android key to an input device and a Linux event code, so `adb shell input keyevent` presses a real button.

```ini
[keys]
BUTTON_A = TRIMUI Player1 BTN_EAST
DPAD_UP = TRIMUI Player1 ABS_HAT0Y -1
BUTTON_L2 = TRIMUI Player1 ABS_Z 255
```

The device name is what the kernel calls it in `/proc/bus/input/devices`, and may contain spaces. For a button, give a
key code. For an axis, give the axis and the value a press writes; the release puts the axis back at rest.

Key names can be written `DPAD_UP`, `KEYCODE_DPAD_UP` or `19`. Supported: `DPAD_UP`, `DPAD_DOWN`, `DPAD_LEFT`,
`DPAD_RIGHT`, `DPAD_CENTER`, `BUTTON_A`, `BUTTON_B`, `BUTTON_X`, `BUTTON_Y`, `BUTTON_L1`, `BUTTON_R1`, `BUTTON_L2`,
`BUTTON_R2`, `BUTTON_THUMBL`, `BUTTON_THUMBR`, `BUTTON_START`, `BUTTON_SELECT`, `BUTTON_MODE`, `HOME`, `BACK`, `MENU`,
`ENTER`, `VOLUME_UP`, `VOLUME_DOWN`, `POWER`.

How to find the right codes for a device: [buttons.md](buttons.md).
