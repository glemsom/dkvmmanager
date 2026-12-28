package vm

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/glemsom/dkvmmanager/internal/domain"
)

const (
	// SysfsUSBBasePath is the base path for USB device entries
	SysfsUSBBasePath = "/sys/bus/usb/devices"
)

// lsusbLineRegex parses lines like:
// Bus 001 Device 005: ID 046d:c52b Logitech, Inc. Unifying Receiver
var lsusbLineRegex = regexp.MustCompile(
	`^Bus\s+(\d+)\s+Device\s+(\d+):\s+ID\s+([0-9a-fA-F]+):([0-9a-fA-F]+)\s+(.+)$`,
)

// USBScanner scans the host for USB devices
type USBScanner struct {
	sysfsPath string
	lsusbPath string
}

// NewUSBScanner creates a new USB scanner using default paths
func NewUSBScanner() *USBScanner {
	return &USBScanner{
		sysfsPath: SysfsUSBBasePath,
		lsusbPath: "lsusb",
	}
}

// ScanDevices scans the host for all USB devices
func (s *USBScanner) ScanDevices() ([]domain.USBDevice, error) {
	output, err := s.runLsusb()
	if err != nil {
		return nil, fmt.Errorf("failed to run lsusb: %w", err)
	}

	return s.parseLsusbOutput(output), nil
}

// runLsusb executes lsusb and returns stdout
func (s *USBScanner) runLsusb() (string, error) {
	cmd := exec.Command(s.lsusbPath)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// parseLsusbOutput parses the output of lsusb
func (s *USBScanner) parseLsusbOutput(output string) []domain.USBDevice {
	var devices []domain.USBDevice

	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		matches := lsusbLineRegex.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		bus, _ := strconv.Atoi(matches[1])
		device, _ := strconv.Atoi(matches[2])
		vendor := strings.ToLower(matches[3])
		product := strings.ToLower(matches[4])
		name := strings.TrimSpace(matches[5])

		devices = append(devices, domain.USBDevice{
			ID:      s.findBusDeviceID(vendor, product, bus, device),
			Vendor:  vendor,
			Product: product,
			Name:    name,
		})
	}

	return devices
}

// findBusDeviceID maps an lsusb "Bus N Device M" line to its sysfs device
// directory name by matching the busnum/devnum attributes. lsusb's Device
// number is the enumeration address, not the port, so the bus/device pair is
// NOT the sysfs path suffix; matching busnum+devnum also keeps identical
// vendor:product devices distinct.
func (s *USBScanner) findBusDeviceID(vendor, product string, bus, device int) string {
	entries, err := os.ReadDir(s.sysfsPath)
	if err != nil {
		return ""
	}

	for _, entry := range entries {
		dirPath := s.sysfsPath + "/" + entry.Name()

		vendorBytes, err := os.ReadFile(dirPath + "/idVendor")
		if err != nil {
			continue
		}
		productBytes, err := os.ReadFile(dirPath + "/idProduct")
		if err != nil {
			continue
		}
		busnumBytes, err := os.ReadFile(dirPath + "/busnum")
		if err != nil {
			continue
		}
		devnumBytes, err := os.ReadFile(dirPath + "/devnum")
		if err != nil {
			continue
		}

		if strings.TrimSpace(string(vendorBytes)) == vendor &&
			strings.TrimSpace(string(productBytes)) == product &&
			strings.TrimSpace(string(busnumBytes)) == strconv.Itoa(bus) &&
			strings.TrimSpace(string(devnumBytes)) == strconv.Itoa(device) {
			return entry.Name()
		}
	}

	return ""
}

// ValidateUSBDevices checks that the given devices exist on the host.
// Returns a list of warnings (non-fatal) and errors (fatal).
type deviceKey struct {
	busID   string
	vendor  string
	product string
}

func ValidateUSBDevices(devices []domain.USBPassthroughDevice) (warnings []string, errors []string) {
	// If no devices to validate, return early
	if len(devices) == 0 {
		return
	}

	seen := make(map[deviceKey]int)
	for _, dev := range devices {
		key := deviceKey{dev.BusID, dev.Vendor, dev.Product}
		if dev.BusID != "" {
			key.vendor, key.product = "", ""
		}
		seen[key]++
		if seen[key] == 2 {
			errors = append(errors, fmt.Sprintf(
				"Duplicate USB device selection %s:%s [%s]: the same device is listed twice; keep one entry",
				dev.Vendor, dev.Product, dev.Name))
		}
	}
	if len(errors) > 0 {
		return
	}

	scanner := NewUSBScanner()
	allDevices, err := scanner.ScanDevices()
	if err != nil {
		errors = append(errors, fmt.Sprintf("Failed to scan USB devices: %v", err))
		return
	}

	byBusID := make(map[string]bool)
	byVendorProduct := make(map[deviceKey]bool)
	for _, d := range allDevices {
		byBusID[d.ID] = true
		byVendorProduct[deviceKey{vendor: d.Vendor, product: d.Product}] = true
	}

	for _, dev := range devices {
		found := byVendorProduct[deviceKey{vendor: dev.Vendor, product: dev.Product}]
		if dev.BusID != "" {
			found = byBusID[dev.BusID]
		}
		if !found {
			errors = append(errors, fmt.Sprintf(
				"USB device %s [%s:%s] not found on host", dev.Name, dev.Vendor, dev.Product))
		}
	}
	return
}
