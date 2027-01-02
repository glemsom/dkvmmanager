package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glemsom/dkvmmanager/internal/config"
	"github.com/glemsom/dkvmmanager/internal/domain"
)

type fakeSysfsTree struct {
	busDir     string
	devicesDir string
}

func newFakeSysfsTree(t *testing.T) *fakeSysfsTree {
	t.Helper()
	root := t.TempDir()
	f := &fakeSysfsTree{
		busDir:     filepath.Join(root, "sys", "bus", "pci", "devices"),
		devicesDir: filepath.Join(root, "sys", "devices"),
	}
	if err := os.MkdirAll(f.busDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.devicesDir, 0755); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fakeSysfsTree) addDeviceDir(t *testing.T, rel string) string {
	t.Helper()
	dir := filepath.Join(f.devicesDir, rel)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func (f *fakeSysfsTree) writeDeviceFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func (f *fakeSysfsTree) linkDevice(t *testing.T, addr, targetDir string) {
	t.Helper()
	if err := os.Symlink(targetDir, filepath.Join(f.busDir, addr)); err != nil {
		t.Fatal(err)
	}
}

func (f *fakeSysfsTree) addRootPort(t *testing.T, rel, currentSpeed, currentWidth, maxSpeed, maxWidth string) string {
	t.Helper()
	dir := f.addDeviceDir(t, rel)
	f.writeDeviceFile(t, dir, "class", "0x060400\n")
	if currentSpeed != "" {
		f.writeDeviceFile(t, dir, "current_link_speed", currentSpeed+"\n")
	}
	if currentWidth != "" {
		f.writeDeviceFile(t, dir, "current_link_width", currentWidth+"\n")
	}
	if maxSpeed != "" {
		f.writeDeviceFile(t, dir, "max_link_speed", maxSpeed+"\n")
	}
	if maxWidth != "" {
		f.writeDeviceFile(t, dir, "max_link_width", maxWidth+"\n")
	}
	return dir
}

func TestFindHostBridgeChildPath_DeviceBehindSwitch(t *testing.T) {
	f := newFakeSysfsTree(t)

	// Host bridge -> root port -> switch upstream port -> switch downstream
	// port -> endpoint. The root port reports x8 while the endpoint reports x16.
	rootPortDir := f.addRootPort(t, "pci0000:00/0000:00:01.1", "8.0 GT/s PCIe", "8", "32.0 GT/s PCIe", "16")
	upstreamDir := f.addDeviceDir(t, "pci0000:00/0000:00:01.1/0000:01:00.0")
	f.writeDeviceFile(t, upstreamDir, "class", "0x060400\n")
	downstreamDir := f.addDeviceDir(t, "pci0000:00/0000:00:01.1/0000:01:00.0/0000:02:00.0")
	f.writeDeviceFile(t, downstreamDir, "class", "0x060400\n")
	endpointDir := f.addDeviceDir(t, "pci0000:00/0000:00:01.1/0000:01:00.0/0000:02:00.0/0000:03:00.0")
	f.writeDeviceFile(t, endpointDir, "class", "0x030000\n")
	f.writeDeviceFile(t, endpointDir, "current_link_speed", "16.0 GT/s PCIe\n")
	f.writeDeviceFile(t, endpointDir, "current_link_width", "16\n")
	f.linkDevice(t, "0000:03:00.0", endpointDir)

	resolved, ok := findHostBridgeChildPath(f.busDir, "0000:03:00.0")
	if !ok {
		t.Fatal("expected to find root port path")
	}
	if resolved != rootPortDir {
		t.Errorf("expected root port path %s, got %s", rootPortDir, resolved)
	}

	caps := resolvePCIeLinkCapabilitiesFromSysfs(f.busDir, "0000:03:00.0")
	if caps.SpeedGTs != 8 || caps.Width != 8 {
		t.Errorf("expected root port capabilities 8 GT/s x8, got %+v", caps)
	}
}

func TestResolvePCIeLinkCapabilitiesFromSysfs_FallbackChain(t *testing.T) {
	tests := []struct {
		name         string
		currentSpeed string
		currentWidth string
		maxSpeed     string
		maxWidth     string
		wantSpeed    float64
		wantWidth    int
	}{
		{
			name:         "current preferred over max",
			currentSpeed: "16.0 GT/s PCIe",
			currentWidth: "8",
			maxSpeed:     "32.0 GT/s PCIe",
			maxWidth:     "16",
			wantSpeed:    16,
			wantWidth:    8,
		},
		{
			name:      "current missing falls back to max",
			maxSpeed:  "8.0 GT/s PCIe",
			maxWidth:  "4",
			wantSpeed: 8,
			wantWidth: 4,
		},
		{
			name:         "current Unknown falls back to max",
			currentSpeed: "Unknown",
			currentWidth: "Unknown",
			maxSpeed:     "16.0 GT/s PCIe",
			maxWidth:     "16",
			wantSpeed:    16,
			wantWidth:    16,
		},
		{
			name:         "current zero width falls back to max",
			currentSpeed: "32.0 GT/s PCIe",
			currentWidth: "0",
			maxSpeed:     "5.0 GT/s PCIe",
			maxWidth:     "2",
			wantSpeed:    5,
			wantWidth:    2,
		},
		{
			name:         "current unaccepted speed falls back to max",
			currentSpeed: "48.0 GT/s PCIe",
			currentWidth: "16",
			maxSpeed:     "32.0 GT/s PCIe",
			maxWidth:     "8",
			wantSpeed:    32,
			wantWidth:    8,
		},
		{
			name:         "current unaccepted width falls back to max",
			currentSpeed: "16.0 GT/s PCIe",
			currentWidth: "3",
			maxSpeed:     "8.0 GT/s PCIe",
			maxWidth:     "8",
			wantSpeed:    8,
			wantWidth:    8,
		},
		{
			name:         "current invalid string falls back to max",
			currentSpeed: "not-a-speed",
			currentWidth: "8",
			maxSpeed:     "8.0 GT/s PCIe",
			maxWidth:     "4",
			wantSpeed:    8,
			wantWidth:    4,
		},
		{
			name:      "all missing uses default",
			wantSpeed: 32,
			wantWidth: 8,
		},
		{
			name:         "invalid max uses default",
			currentSpeed: "Unknown",
			currentWidth: "8",
			maxSpeed:     "0.0 GT/s PCIe",
			maxWidth:     "0",
			wantSpeed:    32,
			wantWidth:    8,
		},
		{
			name:         "max unaccepted width uses default",
			currentSpeed: "Unknown",
			currentWidth: "Unknown",
			maxSpeed:     "16.0 GT/s PCIe",
			maxWidth:     "6",
			wantSpeed:    32,
			wantWidth:    8,
		},
		{
			name:         "gen6 speed is not clamped",
			currentSpeed: "64.0 GT/s PCIe",
			currentWidth: "16",
			maxSpeed:     "64.0 GT/s PCIe",
			maxWidth:     "16",
			wantSpeed:    64,
			wantWidth:    16,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSysfsTree(t)
			f.addRootPort(t, "pci0000:00/0000:00:01.1",
				tt.currentSpeed, tt.currentWidth, tt.maxSpeed, tt.maxWidth)
			epDir := f.addDeviceDir(t, "pci0000:00/0000:00:01.1/0000:01:00.0")
			f.writeDeviceFile(t, epDir, "class", "0x030000\n")
			f.linkDevice(t, "0000:01:00.0", epDir)

			caps := resolvePCIeLinkCapabilitiesFromSysfs(f.busDir, "0000:01:00.0")
			if caps.SpeedGTs != tt.wantSpeed || caps.Width != tt.wantWidth {
				t.Errorf("expected %v GT/s x%d, got %+v", tt.wantSpeed, tt.wantWidth, caps)
			}
		})
	}
}

func TestResolvePCIeLinkCapabilitiesFromSysfs_DirectRootBusEndpointFallback(t *testing.T) {
	f := newFakeSysfsTree(t)

	// Endpoint directly on the root bus: it is not a PCI bridge, so it must
	// not be treated as its own root port.
	epDir := f.addDeviceDir(t, "pci0000:00/0000:00:1f.0")
	f.writeDeviceFile(t, epDir, "class", "0x030000\n")
	f.writeDeviceFile(t, epDir, "current_link_speed", "16.0 GT/s PCIe\n")
	f.writeDeviceFile(t, epDir, "current_link_width", "16\n")
	f.writeDeviceFile(t, epDir, "max_link_speed", "32.0 GT/s PCIe\n")
	f.writeDeviceFile(t, epDir, "max_link_width", "16\n")
	f.linkDevice(t, "0000:00:1f.0", epDir)

	caps := resolvePCIeLinkCapabilitiesFromSysfs(f.busDir, "0000:00:1f.0")
	if caps.SpeedGTs != 32 || caps.Width != 8 {
		t.Errorf("expected default fallback 32 GT/s x8, got %+v", caps)
	}
}

func TestResolvePCIeLinkCapabilitiesFromSysfs_MissingDeviceFallback(t *testing.T) {
	f := newFakeSysfsTree(t)

	caps := resolvePCIeLinkCapabilitiesFromSysfs(f.busDir, "0000:01:00.0")
	if caps.SpeedGTs != 32 || caps.Width != 8 {
		t.Errorf("expected default fallback 32 GT/s x8, got %+v", caps)
	}
}

func TestParsePCIeLinkSpeed(t *testing.T) {
	tests := []struct {
		input  string
		want   float64
		wantOK bool
	}{
		{"2.5 GT/s PCIe", 2.5, true},
		{"5.0 GT/s PCIe", 5, true},
		{"8.0 GT/s PCIe", 8, true},
		{"16.0 GT/s PCIe", 16, true},
		{"32.0 GT/s PCIe", 32, true},
		{"64.0 GT/s PCIe", 64, true},
		{"2.5 GT/s PCIe\n", 2.5, true},
		{"Unknown", 0, false},
		{"", 0, false},
		{"0", 0, false},
		{"0.0 GT/s PCIe", 0, false},
		{"-5.0 GT/s PCIe", 0, false},
		{"48.0 GT/s PCIe", 0, false},
		{"garbage", 0, false},
		{"8 garbage", 0, false},
		{"8 GT/s", 0, false},
		{"8 GT/s PCIe extra", 0, false},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.input), func(t *testing.T) {
			got, ok := parsePCIeLinkSpeed(tt.input)
			if ok != tt.wantOK || got != tt.want {
				t.Errorf("parsePCIeLinkSpeed(%q) = (%v, %v), want (%v, %v)",
					tt.input, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestParsePCIeLinkWidth(t *testing.T) {
	tests := []struct {
		input  string
		want   int
		wantOK bool
	}{
		{"1\n", 1, true},
		{"2", 2, true},
		{"4", 4, true},
		{"8", 8, true},
		{"12", 12, true},
		{"16", 16, true},
		{"32", 32, true},
		{"0", 0, false},
		{"3", 0, false},
		{"6", 0, false},
		{"Unknown", 0, false},
		{"", 0, false},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.input), func(t *testing.T) {
			got, ok := parsePCIeLinkWidth(tt.input)
			if ok != tt.wantOK || got != tt.want {
				t.Errorf("parsePCIeLinkWidth(%q) = (%v, %v), want (%v, %v)",
					tt.input, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestRenderPCIeRootPortArgs(t *testing.T) {
	tests := []struct {
		name    string
		caps    PCIeLinkCapabilities
		wantSpd string
		wantWid int
	}{
		{"2.5 GT/s x1", PCIeLinkCapabilities{SpeedGTs: 2.5, Width: 1}, "2_5", 1},
		{"5 GT/s x2", PCIeLinkCapabilities{SpeedGTs: 5, Width: 2}, "5", 2},
		{"8 GT/s x4", PCIeLinkCapabilities{SpeedGTs: 8, Width: 4}, "8", 4},
		{"16 GT/s x16", PCIeLinkCapabilities{SpeedGTs: 16, Width: 16}, "16", 16},
		{"32 GT/s x8", PCIeLinkCapabilities{SpeedGTs: 32, Width: 8}, "32", 8},
		{"64 GT/s x32", PCIeLinkCapabilities{SpeedGTs: 64, Width: 32}, "64", 32},
		{"zero falls back to default", PCIeLinkCapabilities{}, "32", 8},
		{"invalid speed falls back", PCIeLinkCapabilities{SpeedGTs: 48, Width: 8}, "32", 8},
		{"invalid width falls back", PCIeLinkCapabilities{SpeedGTs: 5, Width: 3}, "5", 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := renderPCIeRootPortArgs("root_port1", 1, tt.caps)
			want := fmt.Sprintf("pcie-root-port,id=root_port1,slot=1,chassis=1,x-speed=%s,x-width=%d",
				tt.wantSpd, tt.wantWid)
			if got != want {
				t.Errorf("renderPCIeRootPortArgs() = %q, want %q", got, want)
			}
		})
	}
}

func TestBuildQEMUArgsPerRootPortCapabilities(t *testing.T) {
	cfg := &config.Config{
		DataFolder: t.TempDir(),
		QEMUPath:   "/usr/bin/qemu-system-x86_64",
	}

	vm := &domain.VM{
		ID:   "1",
		Name: "test-vm",
	}

	runner := NewVMRunner(vm, cfg, RunConfig{
		PCIPassthroughConfig: domain.PCIPassthroughConfig{
			Devices: []domain.PCIPassthroughDevice{
				{Address: "0000:01:00.0"},
				{Address: "0000:01:00.1"},
				{Address: "0000:02:00.0"},
			},
		},
	}, false)

	calls := make(map[string]int)
	runner.pcieLinkResolver = func(deviceAddr string) PCIeLinkCapabilities {
		calls[deviceAddr]++
		switch deviceAddr {
		case "0000:01:00.0":
			return PCIeLinkCapabilities{SpeedGTs: 16, Width: 8}
		case "0000:02:00.0":
			return PCIeLinkCapabilities{SpeedGTs: 2.5, Width: 1}
		default:
			return defaultPCIeLinkCapabilities()
		}
	}

	args := runner.buildQEMUArgs(t.TempDir())

	rootPorts := make(map[string]string)
	for _, arg := range args {
		if !strings.HasPrefix(arg, "pcie-root-port,") {
			continue
		}
		id := strings.Split(arg, ",")[1]
		rootPorts[id] = arg
	}
	if len(rootPorts) != 2 {
		t.Fatalf("expected 2 root ports, got %d: %v", len(rootPorts), rootPorts)
	}
	if got := rootPorts["id=root_port1"]; !strings.Contains(got, "x-speed=16,x-width=8") {
		t.Errorf("root_port1 should advertise 16 GT/s x8, got %s", got)
	}
	if got := rootPorts["id=root_port2"]; !strings.Contains(got, "x-speed=2_5,x-width=1") {
		t.Errorf("root_port2 should advertise 2.5 GT/s x1, got %s", got)
	}

	// Resolution must happen once per unique base device, not per function.
	if calls["0000:01:00.0"] != 1 {
		t.Errorf("expected 1 resolver call for 0000:01:00.0, got %d", calls["0000:01:00.0"])
	}
	if calls["0000:02:00.0"] != 1 {
		t.Errorf("expected 1 resolver call for 0000:02:00.0, got %d", calls["0000:02:00.0"])
	}
	if calls["0000:01:00.1"] != 0 {
		t.Errorf("expected no resolver call for secondary function 0000:01:00.1, got %d", calls["0000:01:00.1"])
	}
}

func TestBuildQEMUArgsRootPortFallbackDefault(t *testing.T) {
	cfg := &config.Config{
		DataFolder: t.TempDir(),
		QEMUPath:   "/usr/bin/qemu-system-x86_64",
	}

	vm := &domain.VM{
		ID:   "1",
		Name: "test-vm",
	}

	runner := NewVMRunner(vm, cfg, RunConfig{
		PCIPassthroughConfig: domain.PCIPassthroughConfig{
			Devices: []domain.PCIPassthroughDevice{
				{Address: "0000:01:00.0"},
			},
		},
	}, false)
	runner.pcieLinkResolver = func(string) PCIeLinkCapabilities {
		return defaultPCIeLinkCapabilities()
	}

	var rootPort string
	for _, arg := range runner.buildQEMUArgs(t.TempDir()) {
		if strings.HasPrefix(arg, "pcie-root-port,") {
			rootPort = arg
		}
	}
	if rootPort == "" {
		t.Fatal("expected a pcie-root-port argument")
	}
	if !strings.Contains(rootPort, "x-speed=32,x-width=8") {
		t.Errorf("expected fallback x-speed=32,x-width=8, got %s", rootPort)
	}
}
