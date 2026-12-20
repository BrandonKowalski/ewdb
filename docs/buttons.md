# Mapping buttons

`adb shell input keyevent BUTTON_A` presses a real button only if `[keys]` in the config says which input device and
event code `BUTTON_A` is (format in [config.md](config.md#keys)). This page is how to find those codes.

The examples are from a TrimUI Brick on its stock firmware with the NextUI frontend. Its finished config is
[examples/trimui-brick-stock/ewdbd.conf](examples/trimui-brick-stock/ewdbd.conf).

## Start from your own button definitions

Your frontend already knows which code is which button. Look there first. NextUI's
[platform.h for the Brick](https://github.com/LoveRetro/NextUI/blob/main/workspace/tg5040/platform/platform.h) has:

```c
#define JOY_A			1
#define JOY_B			0
#define JOY_X			3
#define JOY_Y			2
#define JOY_L1			4
#define JOY_R1			5
#define JOY_SELECT		6
#define JOY_START		7
#define JOY_MENU		8
```

These are SDL joystick button numbers, not event codes. The sections below turn them into codes.

## Find the input devices

```sh
adb shell cat /proc/bus/input/devices
```

On the Brick, the buttons come from a virtual Xbox 360 pad that the firmware's `trimui_inputd` creates:

```
I: Bus=0003 Vendor=045e Product=028e Version=0114
N: Name="TRIMUI Player1"
P: Phys=
S: Sysfs=/devices/virtual/input/input3
U: Uniq=
H: Handlers=kbd js0 event3
B: PROP=0
B: EV=2b
B: KEY=7cdb000000000000 0 0 c000000000000 1800000000000000
B: ABS=3003f
```

The `N:` name is the device name for `[keys]`: `TRIMUI Player1`. Power is on a separate device, `axp2202-pek`.

## Read the KEY and ABS bitmaps

`KEY=` and `ABS=` list the codes the device can send. Each word is 64 bits in hex, highest word first. Bit N of the whole
map, counting from the last word, is code N.

For the Brick's `KEY=7cdb000000000000 0 0 c000000000000 1800000000000000`:

| Word | Bits set | Codes |
| --- | --- | --- |
| last, `1800000000000000` | 59, 60 | 59 `KEY_F1`, 60 `KEY_F2` |
| second last, `c000000000000` | 50, 51 | 114 `KEY_VOLUMEDOWN`, 115 `KEY_VOLUMEUP` |
| first, `7cdb000000000000` | 48, 49, 51, 52, 54, 55, 58 to 62 | 304 `BTN_SOUTH`, 305 `BTN_EAST`, 307 `BTN_NORTH`, 308 `BTN_WEST`, 310 `BTN_TL`, 311 `BTN_TR`, 314 `BTN_SELECT`, 315 `BTN_START`, 316 `BTN_MODE`, 317 `BTN_THUMBL`, 318 `BTN_THUMBR` |

The first word is the fifth from the end, so its bit 48 is code 4 x 64 + 48 = 304.

`ABS=3003f` sets bits 0 to 5 and 16 and 17: `ABS_X`, `ABS_Y`, `ABS_Z`, `ABS_RX`, `ABS_RY`, `ABS_RZ`, `ABS_HAT0X` and
`ABS_HAT0Y`. There are no D-pad or trigger buttons; the D-pad is the hat, and L2 and R2 are `ABS_Z` and `ABS_RZ`.

Code names are the ones in the kernel's `input-event-codes.h`.

## From SDL numbers to codes

SDL numbers a joystick's buttons in ascending code order, starting at `BTN_JOYSTICK` (0x120, 288), then the codes below
it. On the Brick:

| SDL | 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Code | 304 | 305 | 307 | 308 | 310 | 311 | 314 | 315 | 316 | 317 | 318 | 59 | 60 | 114 | 115 |

So NextUI's `JOY_A 1` is code 305, `BTN_EAST`, and `JOY_B 0` is 304, `BTN_SOUTH`.

## Face buttons

The kernel names face buttons by position: `BTN_SOUTH` is the bottom one. Nintendo-style handhelds put A on the
right, so A is usually `BTN_EAST` and B `BTN_SOUTH`. On the Brick:

```ini
BUTTON_A = TRIMUI Player1 BTN_EAST
BUTTON_B = TRIMUI Player1 BTN_SOUTH
BUTTON_X = TRIMUI Player1 BTN_WEST
BUTTON_Y = TRIMUI Player1 BTN_NORTH
```

The mapping belongs to the OS's input driver, not to the hardware. [plastron](https://github.com/ericreinsmidt/plastron)
runs on the same Brick with its own driver, `Brick Gamepad`, and a different
[config](https://github.com/ericreinsmidt/plastron/blob/main/buildroot/board/brick/rootfs-overlay/etc/ewdbd.conf).

## Axes

A D-pad that is a hat takes an axis and a value:

```ini
DPAD_UP = TRIMUI Player1 ABS_HAT0Y -1
DPAD_DOWN = TRIMUI Player1 ABS_HAT0Y 1
```

An analog trigger takes the value of a full press. To find an axis's range, map it to a value it can't take and press
it. `ewdb-input` reports the range and presses nothing:

```
$ adb shell input keyevent BUTTON_L2
ewdb-input: key BUTTON_L2: value 99999 out of range 0..255 on TRIMUI Player1
```

So the Brick's triggers are `ABS_Z 255` and `ABS_RZ 255`. A press writes the value, waits, and puts the axis back at
rest.

## Check on the device

Press a button and look at the screen:

```sh
adb shell input keyevent BUTTON_A
adb exec-out screencap -p > shot.png
```

`input keyevent` checks every name before it presses anything, so an unknown name at the end makes a dry run:

```
$ adb shell input keyevent BUTTON_A --check
ewdb-input: unknown key --check
```

Don't press `POWER` while you are connected over USB. The device goes to sleep and the connection drops.
