// Package vm provides virtual machine management functionality
package vm

import (
	"encoding/binary"
	"strings"
)

// ACPI table constants for SLIC table construction
const (
	acpiHeaderLen   = 36
	slicSig         = "SLIC"
	slicRevision    = 1
	msftCreatorID   = "MSFT"
	msftCreatorRev  = 0x00000001
	slicDataMinLen  = 48 // Minimal SLIC marker + reserved area
)

// ComputeACPIChecksum computes the ACPI checksum for a byte slice.
// The checksum is the byte value X such that the sum of all bytes
// in the table (including the checksum byte at offset 9) modulo 256
// is zero. The caller must ensure the slice is at least 10 bytes long.
func ComputeACPIChecksum(data []byte) byte {
	var sum uint32
	for _, b := range data {
		sum += uint32(b)
	}
	return byte((256 - sum%256) % 256)
}

// BuildSLICTable constructs a minimal ACPI SLIC (Software Licensing) table.
//
// The table header carries the given oemID (up to 6 characters) and
// oemTableID (up to 8 characters). Values shorter than the field width
// are space-padded; longer values are truncated.
//
// QEMU propagates the SLIC table's oem_id and oem_table_id to its RSDT
// and FADT, replacing the default "BOCHS " / "BXPC" identifiers.
func BuildSLICTable(oemID, oemTableID string) []byte {
	// Pad/truncate identifiers to field width
	oemID = padRight(oemID, 6)
	oemTableID = padRight(oemTableID, 8)

	// Build minimal SLIC-specific data after the header
	slicData := make([]byte, slicDataMinLen)
	// Byte 0: marker type (0x00 = Windows marker)
	// The remaining bytes are reserved/zero — sufficient for QEMU to
	// accept the table and propagate the header fields.

	totalLen := acpiHeaderLen + len(slicData)
	buf := make([]byte, totalLen)

	// Signature (4 bytes)
	copy(buf[0:4], slicSig)

	// Length (4 bytes) — little-endian
	binary.LittleEndian.PutUint32(buf[4:8], uint32(totalLen))

	// Revision (1 byte)
	buf[8] = slicRevision

	// Checksum (1 byte) — set to 0 before computing
	buf[9] = 0

	// OEM ID (6 bytes)
	copy(buf[10:16], []byte(oemID))

	// OEM Table ID (8 bytes)
	copy(buf[16:24], []byte(oemTableID))

	// OEM Revision (4 bytes) — little-endian
	binary.LittleEndian.PutUint32(buf[24:28], uint32(1))

	// Creator ID (4 bytes)
	copy(buf[28:32], []byte(msftCreatorID))

	// Creator Revision (4 bytes) — little-endian
	binary.LittleEndian.PutUint32(buf[32:36], msftCreatorRev)

	// SLIC-specific data
	copy(buf[36:], slicData)

	// Compute checksum
	buf[9] = ComputeACPIChecksum(buf)

	return buf
}

// SLICTempFileName returns the file name (not path) used to store the
// SLIC ACPI table for a given VM.
const SLICTempFileName = "slic.dat"

// padRight pads a string with spaces on the right to length n.
// If the string is longer than n, it is truncated.
func padRight(s string, n int) string {
	if len(s) >= n {
		return s[:n]
	}
	return s + strings.Repeat(" ", n-len(s))
}
