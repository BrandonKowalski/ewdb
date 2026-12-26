package dumpsys

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const powerSupplies = "/sys/class/power_supply"

const usageText = "usage: dumpsys battery\n       dumpsys -l\n"

var statuses = map[string]int{
	"Charging":     2,
	"Discharging":  3,
	"Not charging": 4,
	"Full":         5,
}

var healths = map[string]int{
	"Good":                2,
	"Overheat":            3,
	"Dead":                4,
	"Over voltage":        5,
	"Unspecified failure": 6,
	"Cold":                7,
}

func read(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func number(dir, name string) (int, bool) {
	n, err := strconv.Atoi(read(dir, name))
	return n, err == nil
}

func code(names map[string]int, value string) int {
	if n, ok := names[value]; ok {
		return n
	}
	return 1
}

func battery(root string, out io.Writer) {
	dirs, _ := filepath.Glob(filepath.Join(root, "*"))
	sort.Strings(dirs)
	var ac, usb, wireless bool
	bat := ""
	hasLevel := false
	for _, d := range dirs {
		if read(d, "scope") == "Device" {
			continue
		}
		kind := read(d, "type")
		if kind == "Battery" {
			_, ok := number(d, "capacity")
			if bat == "" || ok && !hasLevel {
				bat, hasLevel = d, ok
			}
			continue
		}
		online, _ := number(d, "online")
		if online <= 0 {
			continue
		}
		switch {
		case kind == "Mains":
			ac = true
		case strings.HasPrefix(kind, "USB"):
			usb = true
		case kind == "Wireless":
			wireless = true
		}
	}

	fmt.Fprintln(out, "Current Battery Service state:")
	fmt.Fprintf(out, "  AC powered: %t\n", ac)
	fmt.Fprintf(out, "  USB powered: %t\n", usb)
	fmt.Fprintf(out, "  Wireless powered: %t\n", wireless)
	if bat == "" || read(bat, "present") == "0" {
		fmt.Fprintln(out, "  present: false")
		return
	}
	if n, ok := number(bat, "charge_counter"); ok {
		fmt.Fprintf(out, "  Charge counter: %d\n", n)
	}
	fmt.Fprintf(out, "  status: %d\n", code(statuses, read(bat, "status")))
	fmt.Fprintf(out, "  health: %d\n", code(healths, read(bat, "health")))
	fmt.Fprintln(out, "  present: true")
	if n, ok := number(bat, "capacity"); ok {
		fmt.Fprintf(out, "  level: %d\n", min(max(n, 0), 100))
		fmt.Fprintln(out, "  scale: 100")
	}
	if n, ok := number(bat, "voltage_now"); ok {
		fmt.Fprintf(out, "  voltage: %d\n", n/1000)
	}
	if n, ok := number(bat, "temp"); ok {
		fmt.Fprintf(out, "  temperature: %d\n", n)
	}
	if s := read(bat, "technology"); s != "" {
		fmt.Fprintf(out, "  technology: %s\n", s)
	}
}

func execute(root string, args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 0:
		fmt.Fprint(stderr, usageText)
		return 2
	case len(args) == 1 && args[0] == "battery":
		battery(root, stdout)
		return 0
	case len(args) == 1 && args[0] == "-l":
		fmt.Fprint(stdout, "Currently running services:\n  battery\n")
		return 0
	}
	fmt.Fprintf(stderr, "dumpsys: %s: not available on this device\n", strings.Join(args, " "))
	return 1
}

func Main(args []string, stdout, stderr io.Writer) int {
	return execute(powerSupplies, args, stdout, stderr)
}
