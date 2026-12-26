package dumpsys

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type supply map[string]string

func setup(t *testing.T, supplies map[string]supply) string {
	t.Helper()
	root := t.TempDir()
	for name, files := range supplies {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for file, value := range files {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(value+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

func run(root string, args ...string) (int, string, string) {
	var o, e bytes.Buffer
	code := execute(root, args, &o, &e)
	return code, o.String(), e.String()
}

func TestBattery(t *testing.T) {
	root := setup(t, map[string]supply{
		"axp2202-battery": {
			"type": "Battery", "present": "1", "status": "Charging", "health": "Good", "capacity": "56",
			"voltage_now": "3820000", "temp": "341", "technology": "Li-ion", "charge_counter": "2252320",
		},
		"axp2202-usb": {"type": "USB", "online": "1"},
		"ac":          {"type": "Mains", "online": "0"},
	})
	code, out, errs := run(root, "battery")
	want := `Current Battery Service state:
  AC powered: false
  USB powered: true
  Wireless powered: false
  Charge counter: 2252320
  status: 2
  health: 2
  present: true
  level: 56
  scale: 100
  voltage: 3820
  temperature: 341
  technology: Li-ion
`
	if code != 0 || errs != "" || out != want {
		t.Fatalf("code %d stderr %q out:\n%s", code, errs, out)
	}
}

func TestMissingFilesAreLeftOut(t *testing.T) {
	root := setup(t, map[string]supply{"battery": {"type": "Battery", "capacity": "80"}})
	_, out, _ := run(root, "battery")
	for _, absent := range []string{"voltage", "temperature", "technology", "Charge counter"} {
		if strings.Contains(out, absent) {
			t.Errorf("%s in %q", absent, out)
		}
	}
	for _, present := range []string{"  status: 1\n", "  health: 1\n", "  level: 80\n"} {
		if !strings.Contains(out, present) {
			t.Errorf("no %q in %q", present, out)
		}
	}
}

func TestStatuses(t *testing.T) {
	for status, want := range map[string]string{
		"Unknown": "1", "Charging": "2", "Discharging": "3", "Not charging": "4", "Full": "5",
	} {
		root := setup(t, map[string]supply{"battery": {"type": "Battery", "status": status}})
		if _, out, _ := run(root, "battery"); !strings.Contains(out, "  status: "+want+"\n") {
			t.Errorf("%s: %q", status, out)
		}
	}
}

func TestIgnoresPeripheralBatteries(t *testing.T) {
	root := setup(t, map[string]supply{
		"a-gamepad": {"type": "Battery", "scope": "Device", "capacity": "10"},
		"battery":   {"type": "Battery", "scope": "System", "capacity": "80"},
	})
	if _, out, _ := run(root, "battery"); !strings.Contains(out, "  level: 80\n") {
		t.Fatalf("out %q", out)
	}
}

func TestPrefersBatteryWithLevel(t *testing.T) {
	root := setup(t, map[string]supply{
		"a": {"type": "Battery"},
		"b": {"type": "Battery", "capacity": "80"},
	})
	if _, out, _ := run(root, "battery"); !strings.Contains(out, "  level: 80\n") {
		t.Fatalf("out %q", out)
	}
}

func TestNoBattery(t *testing.T) {
	for _, supplies := range []map[string]supply{
		nil,
		{"battery": {"type": "Battery", "present": "0", "capacity": "50"}},
	} {
		code, out, _ := run(setup(t, supplies), "battery")
		if code != 0 || !strings.Contains(out, "  present: false\n") || strings.Contains(out, "level") {
			t.Fatalf("code %d out %q", code, out)
		}
	}
}

func TestOtherArguments(t *testing.T) {
	if code, out, _ := run(t.TempDir(), "-l"); code != 0 || !strings.Contains(out, "  battery\n") {
		t.Fatalf("code %d out %q", code, out)
	}
	if code, out, errs := run(t.TempDir(), "wifi"); code != 1 || out != "" || errs != "dumpsys: wifi: not available on this device\n" {
		t.Fatalf("code %d out %q stderr %q", code, out, errs)
	}
	if code, _, _ := run(t.TempDir(), "battery", "set", "level", "5"); code != 1 {
		t.Fatalf("code %d", code)
	}
	if code, _, errs := run(t.TempDir()); code != 2 || errs != usageText {
		t.Fatalf("code %d stderr %q", code, errs)
	}
}
