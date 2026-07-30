package vm

import (
	"encoding/binary"
	"testing"
)

// validACPIChecksum returns true if the given byte slice has a valid ACPI checksum.
func validACPIChecksum(data []byte) bool {
	if len(data) < 10 {
		return false
	}
	var sum uint32
	for _, b := range data {
		sum += uint32(b)
	}
	return sum%256 == 0
}

func TestComputeACPIChecksum(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{
			name: "empty slice (just checksum byte)",
			data: []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			name: "simple pattern",
			data: []byte{0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0x00},
		},
		{
			name: "all same bytes",
			data: []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Compute checksum for byte 9
			tt.data[9] = ComputeACPIChecksum(tt.data)
			if !validACPIChecksum(tt.data) {
				t.Errorf("Checksum verification failed for data: %v", tt.data)
			}
		})
	}
}

func TestBuildSLICTable_ValidHeader(t *testing.T) {
	oemID := "ALASKA"
	oemTableID := "A M I "
	table := BuildSLICTable(oemID, oemTableID)

	// Verify minimum length
	minLen := acpiHeaderLen + slicDataMinLen
	if len(table) < minLen {
		t.Errorf("Table too short: got %d bytes, want >= %d", len(table), minLen)
	}

	// Verify signature
	if sig := string(table[0:4]); sig != "SLIC" {
		t.Errorf("Signature: got %q, want %q", sig, "SLIC")
	}

	// Verify length field matches actual length
	length := binary.LittleEndian.Uint32(table[4:8])
	if int(length) != len(table) {
		t.Errorf("Length field: got %d, want %d", length, len(table))
	}

	// Verify revision
	if table[8] != slicRevision {
		t.Errorf("Revision: got %d, want %d", table[8], slicRevision)
	}

	// Verify checksum
	if !validACPIChecksum(table) {
		t.Error("ACPI checksum validation failed")
	}

	// Verify OEM ID (space-padded to 6 chars)
	if got := string(table[10:16]); got != "ALASKA" {
		t.Errorf("oem_id: got %q, want %q", got, "ALASKA")
	}

	// Verify OEM Table ID (space-padded to 8 chars)
	// "A M I " is 6 chars -> padded to 8 with 2 spaces
	if got := string(table[16:24]); got != "A M I   " {
		t.Errorf("oem_table_id: got %q, want %q", got, "A M I   ")
	}

	// Verify creator ID
	if got := string(table[28:32]); got != "MSFT" {
		t.Errorf("creator_id: got %q, want %q", got, "MSFT")
	}

	// Verify creator revision
	creatorRev := binary.LittleEndian.Uint32(table[32:36])
	if creatorRev != msftCreatorRev {
		t.Errorf("creator_revision: got %d, want %d", creatorRev, msftCreatorRev)
	}
}

func TestBuildSLICTable_NotBOCHS(t *testing.T) {
	// Verify that the default BOCHS/BXPC identifiers are not present
	oemIDs := []string{"ALASKA", "ASUSTeK", "ASUS", "American Megatrends"}
	oemTableIDs := []string{"A M I ", "ROG    ", "Zephyrus"}

	for _, oemID := range oemIDs {
		for _, oemTableID := range oemTableIDs {
			table := BuildSLICTable(oemID, oemTableID)
			oemIDField := string(table[10:16])
			oemTableIDField := string(table[16:24])

			// Must NOT be BOCHS or BXPC
			if oemIDField == "BOCHS " {
				t.Errorf("oem_id should not be BOCHS; got %q with %q/%q", oemIDField, oemID, oemTableID)
			}
			if oemTableIDField == "BXPC   " {
				t.Errorf("oem_table_id should not be BXPC; got %q with %q/%q", oemTableIDField, oemID, oemTableID)
			}
		}
	}
}

func TestBuildSLICTable_FieldTruncation(t *testing.T) {
	longID := "VeryLongVendorNameThatExceedsMaximum"
	longTableID := "VeryLongProductNameThatIsWayTooLongForThisField"

	table := BuildSLICTable(longID, longTableID)

	// Should be truncated to field widths
	oemIDField := string(table[10:16])
	oemTableIDField := string(table[16:24])

	if len(oemIDField) != 6 {
		t.Errorf("oem_id field length: got %d, want %d", len(oemIDField), 6)
	}
	if len(oemTableIDField) != 8 {
		t.Errorf("oem_table_id field length: got %d, want %d", len(oemTableIDField), 8)
	}

	// Should contain the first characters of the input
	if oemIDField != "VeryLo" {
		t.Errorf("oem_id truncated to: %q, want %q", oemIDField, "VeryLo")
	}
	// oem_table_id is truncated to 8 chars — "VeryLongP" is 9 chars, so it becomes "VeryLong"
	if oemTableIDField != "VeryLong" {
		t.Errorf("oem_table_id truncated to: %q, want %q", oemTableIDField, "VeryLong")
	}

	// Checksum should still be valid
	if !validACPIChecksum(table) {
		t.Error("ACPI checksum should be valid after truncation")
	}
}

func TestBuildSLICTable_ShortInput(t *testing.T) {
	table := BuildSLICTable("A", "B")

	// Should be space-padded
	if got := string(table[10:16]); got != "A     " {
		t.Errorf("oem_id padded: got %q, want %q", got, "A     ")
	}
	if got := string(table[16:24]); got != "B       " {
		t.Errorf("oem_table_id padded: got %q, want %q", got, "B       ")
	}

	if !validACPIChecksum(table) {
		t.Error("ACPI checksum should be valid for short inputs")
	}
}

func TestBuildSLICTable_EmptyString(t *testing.T) {
	table := BuildSLICTable("", "")

	// Should be all spaces
	if got := string(table[10:16]); got != "      " {
		t.Errorf("empty oem_id: got %q, want 6 spaces", got)
	}
	if got := string(table[16:24]); got != "        " {
		t.Errorf("empty oem_table_id: got %q, want 8 spaces", got)
	}

	if !validACPIChecksum(table) {
		t.Error("ACPI checksum should be valid for empty inputs")
	}
}

func TestBuildSLICTable_RoundTripLength(t *testing.T) {
	table := BuildSLICTable("ALASKA", "A M I ")

	// Length field should match actual byte count
	length := binary.LittleEndian.Uint32(table[4:8])
	if int(length) != len(table) {
		t.Errorf("Length mismatch: header says %d, actual %d", length, len(table))
	}
}

func TestBuildSLICTable_Deterministic(t *testing.T) {
	t1 := BuildSLICTable("ALASKA", "A M I ")
	t2 := BuildSLICTable("ALASKA", "A M I ")

	if len(t1) != len(t2) {
		t.Fatal("Different lengths for same inputs")
	}
	for i := range t1 {
		if t1[i] != t2[i] {
			t.Errorf("Byte %d differs: 0x%02x vs 0x%02x", i, t1[i], t2[i])
		}
	}
}
