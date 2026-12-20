# AGENTS.md

You are probably here to put `ewdbd` into a handheld OS in place of `adbd`. Do these steps in order. The pages linked
from each step are the reference; this file only holds the commands and the decisions.

## Rules

- Never send `POWER` (`input keyevent POWER`) while connected over USB. The device sleeps and the connection drops.
- Before replacing `adbd` while connected through it, set up the timed rollback in
  [integrating.md](docs/integrating.md#switching-over-a-live-connection). Without it, one mistake locks you out.
- If something restarts `adbd` by name, the process must keep the name `adbd`. A wrapper that `exec`s `ewdbd` renames
  it; see [integrating.md](docs/integrating.md#wrap-it).
- Never leave an `ewdbd` you started by hand running next to the one the init system starts. It keeps `ep0` and the
  other can't take over.
- Back up any file before you change it on a device.
- `input keyevent` checks every name before pressing anything. Add an unknown name at the end
  (`input keyevent BUTTON_A --check`) for a dry run.

## 1. Find out about the target

Run on the device (`adb shell` or SSH; these work on BusyBox):

```sh
cat /proc/1/comm
grep -rl adbd /etc/init.d /etc/rc* /opt 2>/dev/null
ps | grep adbd
ls /sys/kernel/config/usb_gadget /sys/class/udc
grep functionfs /proc/mounts
grep -c UDC "$(command -v adbd)"
mount | grep ' / '
cat /proc/bus/input/devices
```

Answer from the output, and from reading the scripts it found:

- What starts `adbd`, and with which arguments?
- Does anything restart it, and does it check by name (`pidof adbd`)?
- Who writes the gadget's `UDC` file: a script, or `adbd` itself (a non-zero `grep -c UDC` suggests `adbd` does)?
- Is the root filesystem writable, or does the config need `state` on another partition?

## 2. Decide how ewdbd takes over

Match the answers to a case in [integrating.md](docs/integrating.md#taking-the-place-of-adbd): start it from the
gadget script, keep the name `adbd`, or wrap it. If `adbd` bound the UDC itself, whatever starts `ewdbd` now has to
([integrating.md](docs/integrating.md#the-usb-gadget)).

## 3. Write the config

Start from [docs/examples/trimui-brick-stock/ewdbd.conf](docs/examples/trimui-brick-stock/ewdbd.conf). Every key is in
[docs/config.md](docs/config.md).

For `[keys]`, find the OS's own button definitions first (the frontend's source or config), then follow
[docs/buttons.md](docs/buttons.md). Mark nothing as done until you have pressed it through `adb shell input keyevent`
and seen the result with `adb exec-out screencap -p`.

## 4. Install

Build the binary ([integrating.md](docs/integrating.md#the-binary)), copy it and the config over, and put it in place
the way step 2 decided. Use the timed rollback whenever you are connected over the `adb` you are replacing.

## 5. Verify

Run every command in [integrating.md](docs/integrating.md#checking-it-works) and compare. `adb shell 'exit 3'; echo $?`
must print `3`, and the push and pull hashes must match. Then arm the boot-time undo from
[integrating.md](docs/integrating.md#switching-over-a-live-connection), reboot, and run them again.

## Changing ewdb itself

- Build: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o ewdbd ./cmd/ewdbd`
- Test: `go test ./...`. The USB tests only build on Linux; on a Mac, run
  `docker run --rm --init -v "$PWD":/src -w /src golang:1.26 go test ./...`. Without `--init` the shell tests fail, because nothing reaps their grandchildren.
- The code has no comments. Keep it that way.
