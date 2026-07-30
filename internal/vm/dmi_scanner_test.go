package vm

import (
	"os"
	"path/filepath"
	"testing"
)

// createMockDMISysfs creates a fake DMI sysfs tree for testing.
func createMockDMISysfs(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	dmiPath := filepath.Join(base, "sys", "class", "dmi", "id")
	if err := os.MkdirAll(dmiPath, 0755); err != nil {
		t.Fatal(err)
	}

	writeDMIFile := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dmiPath, name), []byte(content+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Populate with realistic DMI data
	writeDMIFile("bios_vendor", "American Megatrends Inc.")
	writeDMIFile("bios_version", "1.2.3")
	writeDMIFile("bios_date", "01/01/2023")

	writeDMIFile("product_name", "ROG Zephyrus G14")
	writeDMIFile("product_serial", "ABC123456")
	writeDMIFile("product_uuid", "12345678-1234-1234-1234-123456789abc")
	writeDMIFile("product_version", "1.0")

	writeDMIFile("board_vendor", "ASUSTeK COMPUTER INC.")
	writeDMIFile("board_name", "GA401QM")
	writeDMIFile("board_serial", "B0ARD123")
	writeDMIFile("board_version", "Rev 1.0")

	writeDMIFile("chassis_vendor", "ASUSTeK COMPUTER INC.")
	writeDMIFile("chassis_serial", "CHASSIS123")
	writeDMIFile("chassis_asset_tag", "No Asset Tag")

	return dmiPath
}

func TestDMIScanner_ScanDMI(t *testing.T) {
	dmiPath := createMockDMISysfs(t)
	scanner := NewDMIScannerWithPath(dmiPath)

	dmi := scanner.ScanDMI()

	// Verify all fields are populated
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"BiosVendor", dmi.BiosVendor, "American Megatrends Inc."},
		{"BiosVersion", dmi.BiosVersion, "1.2.3"},
		{"BiosDate", dmi.BiosDate, "01/01/2023"},
		{"ProductName", dmi.ProductName, "ROG Zephyrus G14"},
		{"ProductSerial", dmi.ProductSerial, "ABC123456"},
		{"ProductUUID", dmi.ProductUUID, "12345678-1234-1234-1234-123456789abc"},
		{"ProductVersion", dmi.ProductVersion, "1.0"},
		{"BoardVendor", dmi.BoardVendor, "ASUSTeK COMPUTER INC."},
		{"BoardName", dmi.BoardName, "GA401QM"},
		{"BoardSerial", dmi.BoardSerial, "B0ARD123"},
		{"BoardVersion", dmi.BoardVersion, "Rev 1.0"},
		{"ChassisVendor", dmi.ChassisVendor, "ASUSTeK COMPUTER INC."},
		{"ChassisSerial", dmi.ChassisSerial, "CHASSIS123"},
		{"ChassisAssetTag", dmi.ChassisAssetTag, "No Asset Tag"},
	}

	for _, tc := range tests {
		if tc.value != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.value, tc.want)
		}
	}

	if dmi.IsEmpty() {
		t.Error("IsEmpty() returned true for populated DMI data")
	}
}

func TestDMIScanner_ScanDMI_Partial(t *testing.T) {
	base := t.TempDir()
	dmiPath := filepath.Join(base, "sys", "class", "dmi", "id")
	if err := os.MkdirAll(dmiPath, 0755); err != nil {
		t.Fatal(err)
	}

	// Only write a subset of files
	if err := os.WriteFile(filepath.Join(dmiPath, "bios_vendor"), []byte("AMI\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dmiPath, "product_name"), []byte("Test Product\n"), 0644); err != nil {
		t.Fatal(err)
	}

	scanner := NewDMIScannerWithPath(dmiPath)
	dmi := scanner.ScanDMI()

	if dmi.BiosVendor != "AMI" {
		t.Errorf("BiosVendor = %q, want %q", dmi.BiosVendor, "AMI")
	}
	if dmi.ProductName != "Test Product" {
		t.Errorf("ProductName = %q, want %q", dmi.ProductName, "Test Product")
	}
	// Missing fields should be empty
	if dmi.BiosVersion != "" {
		t.Errorf("BiosVersion should be empty, got %q", dmi.BiosVersion)
	}
	if dmi.BoardVendor != "" {
		t.Errorf("BoardVendor should be empty, got %q", dmi.BoardVendor)
	}

	if dmi.IsEmpty() {
		t.Error("IsEmpty() returned true for partially populated DMI data")
	}
}

func TestDMIScanner_ScanDMI_Empty(t *testing.T) {
	// Non-existent path - should return empty struct
	scanner := NewDMIScannerWithPath("/nonexistent/path")
	dmi := scanner.ScanDMI()

	if !dmi.IsEmpty() {
		t.Error("IsEmpty() returned false for empty DMI data")
	}
}

func TestDMIScanner_ScanDMI_MissingFile(t *testing.T) {
	base := t.TempDir()
	dmiPath := filepath.Join(base, "sys", "class", "dmi", "id")
	if err := os.MkdirAll(dmiPath, 0755); err != nil {
		t.Fatal(err)
	}

	// Create directory but don't write any files
	scanner := NewDMIScannerWithPath(dmiPath)
	dmi := scanner.ScanDMI()

	if !dmi.IsEmpty() {
		t.Error("IsEmpty() returned false when no DMI files exist")
	}
}

func TestDMIScanner_ValidatePaths(t *testing.T) {
	// Valid path
	dmiPath := createMockDMISysfs(t)
	if err := ValidateDMIScannerPaths(dmiPath); err != nil {
		t.Errorf("ValidateDMIScannerPaths(%q) = %v, want nil", dmiPath, err)
	}

	// Non-existent path
	if err := ValidateDMIScannerPaths("/nonexistent"); err == nil {
		t.Error("ValidateDMIScannerPaths(/nonexistent) = nil, want error")
	}

	// File path (not directory)
	tmpFile := filepath.Join(t.TempDir(), "testfile")
	if err := os.WriteFile(tmpFile, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDMIScannerPaths(tmpFile); err == nil {
		t.Error("ValidateDMIScannerPaths(file) = nil, want error")
	}
}

func TestHostDMI_IsEmpty(t *testing.T) {
	tests := []struct {
		name  string
		dmi   HostDMI
		empty bool
	}{
		{"zero value", HostDMI{}, true},
		{"bios vendor only", HostDMI{BiosVendor: "AMI"}, false},
		{"product name only", HostDMI{ProductName: "Test"}, false},
		{"board vendor only", HostDMI{BoardVendor: "Intel"}, false},
		{"chassis vendor only", HostDMI{ChassisVendor: "Dell"}, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.dmi.IsEmpty()
			if got != tc.empty {
				t.Errorf("IsEmpty() = %v, want %v", got, tc.empty)
			}
		})
	}
}
