# Integrating ewdb into a distribution

This page is for people who build an OS image and want `ewdbd` in it in place of `adbd`.

## The binary

`ewdbd` is one static binary with no cgo, so it runs on any libc and on Linux 3.2 or newer. Build it for arm64 or
32-bit armv7 with Go 1.26:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o ewdbd ./cmd/ewdbd
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -o ewdbd ./cmd/ewdbd
```

CI builds both on every push ([build.yml](../.github/workflows/build.yml)). `ewdbd -version` prints the commit it was
built from.

The same binary carries the [bundled tools](tools.md).

## Taking the place of adbd

Find out what starts the stock `adbd` on your OS, with which arguments, and whether anything watches it. Then pick
whichever of these fits.

### Start it from your gadget script

If your OS already has a script that sets up the USB gadget, start `ewdbd` there. [BaseOS](https://github.com/pvaibhav/BaseOS)
installs `/usr/sbin/ewdbd` and starts it from
[usb-gadget-adb](https://github.com/pvaibhav/BaseOS/blob/main/rootfs/overlay/usr/sbin/usb-gadget-adb), which also sets
up the gadget and binds the UDC. Its
[USB adb notes](https://github.com/pvaibhav/BaseOS/blob/main/docs/08-usb-adb-and-otg.md) describe the whole setup.
[dsOS](https://github.com/slot-cfw/dsOS) builds `ewdbd` into its image too; its
[config](https://github.com/slot-cfw/dsOS/blob/main/buildroot/board/rgds-plus/rootfs/etc/ewdbd.conf) shows `[input]`,
`[logcat]`, `[bugreport]` and two screens.

### Keep the name adbd

On muOS, `/opt/muos/script/system/usb_gadget.sh` starts `/usr/bin/adbd` again and rebinds the UDC whenever
`pidof adbd` finds nothing. If `ewdbd` runs under its own name, the script keeps doing that. Install it as
`/usr/bin/ewdbd` and make `/usr/bin/adbd` a link to it; it runs as the daemon under either name.

The first switch from the stock `adbd` on muOS can leave the host silent until the UDC is bound again. Restarts after
that reconnect in about 3 s. If you switch over a live connection, add the rebind to the switch script (below), right
after the restart:

```sh
sleep 3
echo "" > /sys/kernel/config/usb_gadget/g1/UDC
ls /sys/class/udc | head -n 1 > /sys/kernel/config/usb_gadget/g1/UDC
```

### Wrap it

TrimUI's stock firmware starts `/bin/adbd -D` from `/etc/init.d/adbd`. `ewdbd` rejects arguments it doesn't know,
and the stock `adbd` bound the UDC itself, which `ewdbd` doesn't. [This wrapper](examples/trimui-brick-stock/adbd)
replaces `/bin/adbd`. It writes the serial file, binds the UDC once `ep1` exists, and then `exec`s `ewdbd`, so the
init system still tracks the right process.

After the `exec` the process is named `ewdbd`. If your OS both passes arguments and watches `pidof adbd`, exec a link
named `adbd` instead, for example `ln -s /usr/bin/ewdbd /usr/libexec/ewdb/adbd` and `exec /usr/libexec/ewdb/adbd` at
the end of the wrapper. `ewdbd` runs as the daemon under that name too.

`ewdbd` serves USB within the same time the old daemon did. On dsOS that is about 2.6 s from kernel start.

## The config

Install the config at `/etc/ewdbd.conf`, or pass another path with `-c`. If your root filesystem is read-only, point
`state` at a writable directory: a valid `<state>/ewdbd.conf` there replaces the one in the image. BaseOS uses
`state = /data/ewdb`.

Check the config when you build the image. BaseOS runs `ewdbd getprop` against the generated file and fails the build
if the model or device is wrong:

```sh
[ "$(EWDB_CONFIG=rootfs/etc/ewdbd.conf ewdbd getprop ro.product.model)" = "$MODEL" ] || exit 1
```

All keys: [config.md](config.md). Filling in `[keys]` for your buttons: [buttons.md](buttons.md).

## The USB gadget

Your OS sets up a configfs gadget with a FunctionFS function and mounts it, by default at `/dev/usb-ffs/adb`:

```sh
mkdir -p $G/functions/ffs.adb
ln -s $G/functions/ffs.adb $G/configs/c.1/ffs.adb
mkdir -p /dev/usb-ffs/adb
mount -t functionfs adb /dev/usb-ffs/adb
```

Set `usb = ffs:DIR` in the config if you mount it elsewhere. Older kernels with the `f_adb` gadget use
`/dev/android_adb` instead, which `usb = auto` also tries.

Then start `ewdbd` and bind the UDC. `ewdbd` never writes the gadget's `UDC` file. It writes its USB descriptors
to `ep0`, and the kernel creates `ep1` and `ep2`. The gadget can only be bound after that, so wait for `ep1`:

```sh
i=0
while [ ! -e /dev/usb-ffs/adb/ep1 ] && [ $i -lt 100 ]; do sleep 0.1; i=$((i+1)); done
[ -n "$(cat $G/UDC)" ] || ls /sys/class/udc | head -n 1 > $G/UDC
```

When the process holding `ep0` exits, the kernel unbinds the gadget, so whatever starts `ewdbd` again has to bind it
again.

Bring up loopback too. `adb forward` and `adb reverse` with `tcp:` connect to 127.0.0.1, and some minimal images leave
`lo` down.

### When a host goes quiet

If a host stops reading, or a new host never says hello after a reset, `ewdbd` takes the gadget off the bus through
the UDC's `soft_connect` and puts it back, so the host starts over. It does this once, then waits for the host.

### Composite gadgets

If your gadget also carries a network or storage, taking it off the bus drops those too. Set `keep_bus = true` in
`[device]`. `ewdbd` then reopens its endpoints without touching the bus. If a host ever stays stuck, `adb reconnect`
on the host brings it back.

### Windows

`ewdbd` sends Microsoft OS descriptors with its USB descriptors: the WinUSB compatible ID and the interface GUID
`adb.exe` looks for. With them, Windows loads WinUSB by itself and `adb` sees the device with no driver installed.
They only take effect when the gadget turns them on:

```sh
echo 1 > $G/os_desc/use
echo 0xcd > $G/os_desc/b_vendor_code
echo MSFT100 > $G/os_desc/qw_sign
ln -s $G/configs/b.1 $G/os_desc/
```

Use your configuration's name in place of `b.1`. This was tested from Windows 11 with no driver installed on an
Anbernic RG DS Plus (RK356x, Linux 7.1.2) in [PR #2](https://github.com/BrandonKowalski/ewdb/pull/2). A kernel that
refuses OS descriptors gets the same descriptors as without them, and Windows needs a driver installed by hand.

## Checking it works

With the device on USB, each of these should behave as shown. The output is from a TrimUI Brick on its stock firmware.

```
$ adb devices -l
List of devices attached
4c000c5e2683474211d    device usb:34603008X product:brick model:TrimUI_Brick device:brick transport_id:1

$ adb shell 'exit 3'; echo $?
3

$ adb shell getprop ro.product.model
TrimUI Brick

$ adb push blob /mnt/UDISK/blob
blob: 1 file pushed, 0 skipped. 6.9 MB/s (67108864 bytes in 9.270s)
$ adb pull /mnt/UDISK/blob blob.back
/mnt/UDISK/blob: 1 file pulled, 0 skipped. 7.5 MB/s (67108864 bytes in 8.508s)
$ shasum blob blob.back
367f44d2114599ad0d8db1900d20d2f4293228b7  blob
367f44d2114599ad0d8db1900d20d2f4293228b7  blob.back

$ adb exec-out screencap -p > shot.png && file shot.png
shot.png: PNG image data, 1024 x 768, 8-bit/color RGB, non-interlaced

$ adb logcat -d | tail -3
Dec 19 22:27:58 block: Unkown action change
Dec 19 22:27:58 block: Unkown action change
Dec 19 22:27:58 block: Unkown action change
```

Check the exit code first: the stock `adbd` on most handhelds always returns 0. The hashes must match. `logcat`
shows whatever your system log holds.

## Switching over a live connection

If you are connected through the `adb` you are about to replace, a mistake leaves you with no way in. Install first,
keeping the stock daemon next to where it was. For TrimUI's stock firmware:

```sh
cp ewdbd /usr/bin/ewdbd
cp ewdbd.conf /etc/ewdbd.conf
mv /bin/adbd /bin/adbd.stock
cp adbd /bin/adbd
```

Then make the switch from a script that undoes it unless you confirm in time:

```sh
#!/bin/sh
rm -f /tmp/ewdb-ok
/etc/init.d/adbd restart
sleep 60
[ -e /tmp/ewdb-ok ] && exit 0
/etc/init.d/adbd stop
mv /bin/adbd.stock /bin/adbd
echo "" > /sys/kernel/config/usb_gadget/g1/UDC
/etc/init.d/adbd start
```

Run it detached (`setsid nohup ./switch.sh >/dev/null 2>&1 </dev/null &`). When the device comes back on `ewdbd`,
run `adb shell touch /tmp/ewdb-ok`. Adjust the paths to how your OS starts `adbd`.

The first reboot starts `ewdbd` a different way, from the boot scripts, so arm the same undo before it. Add a line to a
script that runs late in boot (`/etc/rc.local` on TrimUI's firmware) that waits, checks for the marker, and restores the
stock daemon, then reboot and touch the marker once the device is back. Remove the line afterwards:

```sh
(sleep 120; [ -e /tmp/ewdb-ok ] || { /etc/init.d/adbd stop; mv /bin/adbd.stock /bin/adbd; echo "" > /sys/kernel/config/usb_gadget/g1/UDC; /etc/init.d/adbd start; }) &
```

Don't leave a copy of `ewdbd` you started by hand running next to the one your init system starts. The first one
keeps `ep0`, and the second can't take over.
