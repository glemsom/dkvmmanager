package vm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glemsom/dkvmmanager/internal/config"
	"github.com/glemsom/dkvmmanager/internal/domain"
)

func TestBuildQEMUArgsNonAdjacentMultifunction(t *testing.T) {
	dir := t.TempDir()
	vmDir := filepath.Join(dir, "vms", "1")
	if err := os.MkdirAll(vmDir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"OVMF_CODE.fd", "OVMF_VARS.fd"} {
		if err := os.WriteFile(filepath.Join(vmDir, f), []byte("fake"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	runner := NewVMRunner(&domain.VM{ID: "1", Name: "test-vm"},
		&config.Config{DataFolder: dir, QEMUPath: "/usr/bin/qemu-system-x86_64"},
		RunConfig{PCIPassthroughConfig: domain.PCIPassthroughConfig{
			Devices: []domain.PCIPassthroughDevice{
				{Address: "0000:01:00.0"},
				{Address: "0000:02:00.0"},
				{Address: "0000:01:00.1"},
			},
		}}, false)
	// Keep this test independent of the host's real sysfs tree.
	runner.pcieLinkResolver = func(string) PCIeLinkCapabilities {
		return defaultPCIeLinkCapabilities()
	}

	var gpuArgs []string
	for _, a := range runner.buildQEMUArgs(vmDir) {
		if strings.HasPrefix(a, "vfio-pci,host=0000:01:00.") {
			gpuArgs = append(gpuArgs, a)
		}
	}
	if len(gpuArgs) != 2 {
		t.Fatalf("Expected 2 vfio-pci args for 0000:01:00.x, got %d: %v", len(gpuArgs), gpuArgs)
	}

	if !strings.Contains(gpuArgs[0], "addr=00.0") || !strings.Contains(gpuArgs[0], "multifunction=on") {
		t.Errorf("Function 0 should get addr=00.0 and multifunction=on, got: %s", gpuArgs[0])
	}
	if !strings.Contains(gpuArgs[1], "addr=00.1") {
		t.Errorf("Function 1 should get addr=00.1, got: %s", gpuArgs[1])
	}
}
