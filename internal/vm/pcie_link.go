package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultSysfsPCIDevicesPath = "/sys/bus/pci/devices"

// PCIeLinkCapabilities describes a PCIe link's speed and width independently
// of any hypervisor command-line syntax.
type PCIeLinkCapabilities struct {
	SpeedGTs float64 // 2.5, 5, 8, 16, 32, or 64 GT/s
	Width    int     // 1, 2, 4, 8, 12, 16, or 32 lanes
}

// pcieSpeedTokens maps PCIe link speeds to QEMU 11.1 x-speed tokens. The
// accepted speed values are derived from this table.
var pcieSpeedTokens = []struct {
	gts   float64
	token string
}{
	{2.5, "2_5"},
	{5, "5"},
	{8, "8"},
	{16, "16"},
	{32, "32"},
	{64, "64"},
}

// pcieAcceptedWidths lists the link widths accepted by QEMU 11.1 x-width.
var pcieAcceptedWidths = []int{1, 2, 4, 8, 12, 16, 32}

// defaultPCIeLinkCapabilities returns the fallback advertised when host sysfs
// data is unavailable or invalid: PCIe 5.0 (32 GT/s) x8.
func defaultPCIeLinkCapabilities() PCIeLinkCapabilities {
	return PCIeLinkCapabilities{SpeedGTs: 32, Width: 8}
}

func isAcceptedPCIeSpeed(speed float64) bool {
	for _, entry := range pcieSpeedTokens {
		if entry.gts == speed {
			return true
		}
	}
	return false
}

func isAcceptedPCIeWidth(width int) bool {
	for _, accepted := range pcieAcceptedWidths {
		if accepted == width {
			return true
		}
	}
	return false
}

func qemuPCIeSpeedToken(speed float64) (string, bool) {
	for _, entry := range pcieSpeedTokens {
		if entry.gts == speed {
			return entry.token, true
		}
	}
	return "", false
}

// parsePCIeLinkSpeed parses a sysfs link speed string of the form
// "<number> GT/s PCIe" (e.g. "32.0 GT/s PCIe" or "2.5 GT/s PCIe") into GT/s.
func parsePCIeLinkSpeed(s string) (float64, bool) {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) != 3 || fields[1] != "GT/s" || fields[2] != "PCIe" {
		return 0, false
	}
	speed, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || !isAcceptedPCIeSpeed(speed) {
		return 0, false
	}
	return speed, true
}

// parsePCIeLinkWidth parses a sysfs link width string like "8" into lanes.
func parsePCIeLinkWidth(s string) (int, bool) {
	width, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || !isAcceptedPCIeWidth(width) {
		return 0, false
	}
	return width, true
}

// resolveHostPCIeLinkCapabilities detects host root port link capabilities
// for a PCI device using the real sysfs tree.
func resolveHostPCIeLinkCapabilities(deviceAddr string) PCIeLinkCapabilities {
	return resolvePCIeLinkCapabilitiesFromSysfs(defaultSysfsPCIDevicesPath, deviceAddr)
}

// resolvePCIeLinkCapabilitiesFromSysfs detects link capabilities for the PCIe
// root port above deviceAddr. It reads current_link_speed/width first, then
// falls back to max_link_speed/width, then to the built-in default.
func resolvePCIeLinkCapabilitiesFromSysfs(sysfsDevices, deviceAddr string) PCIeLinkCapabilities {
	rootPortPath, ok := findHostBridgeChildPath(sysfsDevices, deviceAddr)
	if !ok {
		return defaultPCIeLinkCapabilities()
	}

	// Ensure the resolved device is a PCI bridge (class 0x0604). An endpoint
	// directly on the root bus is not a root port and must use the fallback.
	classData, err := os.ReadFile(filepath.Join(rootPortPath, "class"))
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(classData)), "0x0604") {
		return defaultPCIeLinkCapabilities()
	}

	if caps, ok := readLinkCapabilities(rootPortPath, "current_link_speed", "current_link_width"); ok {
		return caps
	}
	if caps, ok := readLinkCapabilities(rootPortPath, "max_link_speed", "max_link_width"); ok {
		return caps
	}
	return defaultPCIeLinkCapabilities()
}

// findHostBridgeChildPath resolves deviceAddr under sysfsDevices and walks up
// the sysfs path to the PCI device directly below the host bridge directory
// (whose name starts with "pci", e.g. "pci0000:00").
func findHostBridgeChildPath(sysfsDevices, deviceAddr string) (string, bool) {
	devicePath, err := filepath.EvalSymlinks(filepath.Join(sysfsDevices, deviceAddr))
	if err != nil {
		return "", false
	}

	cur := filepath.Clean(devicePath)
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		if strings.HasPrefix(filepath.Base(parent), "pci") {
			return cur, true
		}
		cur = parent
	}
}

func readLinkCapabilities(devicePath, speedFile, widthFile string) (PCIeLinkCapabilities, bool) {
	speedData, err := os.ReadFile(filepath.Join(devicePath, speedFile))
	if err != nil {
		return PCIeLinkCapabilities{}, false
	}
	speed, ok := parsePCIeLinkSpeed(string(speedData))
	if !ok {
		return PCIeLinkCapabilities{}, false
	}

	widthData, err := os.ReadFile(filepath.Join(devicePath, widthFile))
	if err != nil {
		return PCIeLinkCapabilities{}, false
	}
	width, ok := parsePCIeLinkWidth(string(widthData))
	if !ok {
		return PCIeLinkCapabilities{}, false
	}

	return PCIeLinkCapabilities{SpeedGTs: speed, Width: width}, true
}

// renderPCIeRootPortArgs formats a pcie-root-port -device argument. This is
// the single place that encodes QEMU 11.1's x-speed/x-width property syntax;
// updating for a future QEMU version should only require changes here and in
// the pcieSpeedTokens/pcieAcceptedWidths tables above.
func renderPCIeRootPortArgs(busName string, slot int, caps PCIeLinkCapabilities) string {
	fallback := defaultPCIeLinkCapabilities()

	speed, ok := qemuPCIeSpeedToken(caps.SpeedGTs)
	if !ok {
		speed, _ = qemuPCIeSpeedToken(fallback.SpeedGTs)
	}

	width := caps.Width
	if !isAcceptedPCIeWidth(width) {
		width = fallback.Width
	}

	return fmt.Sprintf("pcie-root-port,id=%s,slot=%d,chassis=%d,x-speed=%s,x-width=%d",
		busName, slot, slot, speed, width)
}
