// Package vm provides virtual machine management functionality
package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// SysfsDMIPath is the base path for DMI entries in sysfs
	SysfsDMIPath = "/sys/class/dmi/id"
)

// HostDMI represents the host DMI (Desktop Management Interface) data,
// read from /sys/class/dmi/id/ on the host system.
type HostDMI struct {
	// Type 0 — BIOS Information
	BiosVendor  string `json:"bios_vendor" yaml:"bios_vendor"`
	BiosVersion string `json:"bios_version" yaml:"bios_version"`
	BiosDate    string `json:"bios_date" yaml:"bios_date"`

	// Type 1 — System Information
	ProductName   string `json:"product_name" yaml:"product_name"`
	ProductSerial string `json:"product_serial" yaml:"product_serial"`
	ProductUUID   string `json:"product_uuid" yaml:"product_uuid"`
	ProductVersion string `json:"product_version" yaml:"product_version"`

	// Type 2 — Board Information
	BoardVendor string `json:"board_vendor" yaml:"board_vendor"`
	BoardName   string `json:"board_name" yaml:"board_name"`
	BoardSerial string `json:"board_serial" yaml:"board_serial"`
	BoardVersion string `json:"board_version" yaml:"board_version"`

	// Type 3 — Chassis Information
	ChassisVendor   string `json:"chassis_vendor" yaml:"chassis_vendor"`
	ChassisSerial   string `json:"chassis_serial" yaml:"chassis_serial"`
	ChassisAssetTag string `json:"chassis_asset_tag" yaml:"chassis_asset_tag"`
}

// DMIScanner scans the host for DMI information from sysfs.
type DMIScanner struct {
	sysfsPath string
}

// NewDMIScanner creates a new DMI scanner using default sysfs paths.
func NewDMIScanner() *DMIScanner {
	return &DMIScanner{
		sysfsPath: SysfsDMIPath,
	}
}

// NewDMIScannerWithPath creates a new DMI scanner with a custom sysfs path (for testing).
func NewDMIScannerWithPath(sysfsPath string) *DMIScanner {
	return &DMIScanner{
		sysfsPath: sysfsPath,
	}
}

// ScanDMI reads the host DMI data from sysfs.
// Returns a zero-value HostDMI (not nil) on error — callers should check
// whether the returned struct has any populated fields.
func (s *DMIScanner) ScanDMI() HostDMI {
	var dmi HostDMI

	dmi.BiosVendor = s.readFile("bios_vendor")
	dmi.BiosVersion = s.readFile("bios_version")
	dmi.BiosDate = s.readFile("bios_date")

	dmi.ProductName = s.readFile("product_name")
	dmi.ProductSerial = s.readFile("product_serial")
	dmi.ProductUUID = s.readFile("product_uuid")
	dmi.ProductVersion = s.readFile("product_version")

	dmi.BoardVendor = s.readFile("board_vendor")
	dmi.BoardName = s.readFile("board_name")
	dmi.BoardSerial = s.readFile("board_serial")
	dmi.BoardVersion = s.readFile("board_version")

	dmi.ChassisVendor = s.readFile("chassis_vendor")
	dmi.ChassisSerial = s.readFile("chassis_serial")
	dmi.ChassisAssetTag = s.readFile("chassis_asset_tag")

	return dmi
}

// IsEmpty returns true if the HostDMI struct has no populated fields.
// Used to check whether DMI data was successfully read from the host.
func (h HostDMI) IsEmpty() bool {
	return h.BiosVendor == "" &&
		h.BiosVersion == "" &&
		h.BiosDate == "" &&
		h.ProductName == "" &&
		h.ProductSerial == "" &&
		h.ProductUUID == "" &&
		h.ProductVersion == "" &&
		h.BoardVendor == "" &&
		h.BoardName == "" &&
		h.BoardSerial == "" &&
		h.BoardVersion == "" &&
		h.ChassisVendor == "" &&
		h.ChassisSerial == "" &&
		h.ChassisAssetTag == ""
}

// readFile reads the content of a sysfs DMI file, trimming trailing whitespace.
// Returns empty string on any error (missing file, permission denied, etc.).
func (s *DMIScanner) readFile(name string) string {
	path := filepath.Join(s.sysfsPath, name)
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// ValidateDMIScannerPaths checks that the DMI sysfs directory exists and is readable.
// Returns an error describing the first problem encountered.
func ValidateDMIScannerPaths(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("DMI sysfs path does not exist: %s", path)
		}
		return fmt.Errorf("cannot access DMI sysfs path %s: %w", path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("DMI sysfs path %s is not a directory", path)
	}
	return nil
}
