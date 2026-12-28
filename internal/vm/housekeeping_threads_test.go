package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/glemsom/dkvmmanager/internal/domain"
)

func TestIsRCUKernelThreadName(t *testing.T) {
	tests := []struct {
		name string
		comm string
		want bool
	}{
		{"offloaded callback current kernel", "rcuop/0", true},
		{"offloaded grace period current kernel", "rcuog/12", true},
		{"offloaded callback older kernel", "rcuo3", true},
		{"offloaded callback legacy slash", "rcuo/4", true},
		{"global preempt", "rcu_preempt", true},
		{"global sched", "rcu_sched", true},
		{"global tasks", "rcu_tasks_kthread", true},
		{"global tasks trace", "rcu_tasks_trace_kthread", true},
		{"global expedited worker", "rcu_exp_gp_kthread_worker", true},
		{"empty", "", false},
		{"rcuo alone", "rcuo", false},
		{"rcuop without cpu", "rcuop", false},
		{"rcuop invalid suffix", "rcuop/abc", false},
		{"user process", "qemu-system-x86", false},
		{"unrelated rcu prefix", "rcuc/0", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRCUKernelThreadName(tc.comm); got != tc.want {
				t.Errorf("isRCUKernelThreadName(%q) = %v, want %v", tc.comm, got, tc.want)
			}
		})
	}
}

func TestFindRCUKernelThreads(t *testing.T) {
	procRoot := t.TempDir()
	writeComm := func(pid int, comm string) {
		t.Helper()
		dir := filepath.Join(procRoot, fmt.Sprintf("%d", pid))
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	writeComm(10, "rcu_preempt")
	writeComm(3, "rcuog/2")
	writeComm(1, "rcuop/0")
	writeComm(4, "qemu-system-x86")
	writeComm(5, "rcu_tasks_kthread")
	// PID 6 has no comm file (process disappeared during scan).
	if err := os.MkdirAll(filepath.Join(procRoot, "6"), 0755); err != nil {
		t.Fatal(err)
	}
	// Non-PID /proc entries must be ignored.
	if err := os.MkdirAll(filepath.Join(procRoot, "self"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(procRoot, "meminfo"), []byte("MemTotal: 0\n"), 0644); err != nil {
		t.Fatal(err)
	}

	threads, err := findRCUKernelThreads(procRoot)
	if err != nil {
		t.Fatalf("findRCUKernelThreads: %v", err)
	}

	want := []kernelThread{
		{PID: 1, Comm: "rcuop/0"},
		{PID: 3, Comm: "rcuog/2"},
		{PID: 5, Comm: "rcu_tasks_kthread"},
		{PID: 10, Comm: "rcu_preempt"},
	}
	if !reflect.DeepEqual(threads, want) {
		t.Fatalf("threads = %+v, want %+v", threads, want)
	}
}

func TestFindRCUKernelThreadsMissingProc(t *testing.T) {
	if _, err := findRCUKernelThreads(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Fatal("expected error for missing proc root")
	}
}

func TestPinHousekeepingKernelThreads(t *testing.T) {
	procRoot := t.TempDir()
	writeProcComm(t, procRoot, 11, "rcuop/1")
	writeProcComm(t, procRoot, 12, "rcuog/1")
	writeProcComm(t, procRoot, 13, "rcu_preempt")
	writeProcComm(t, procRoot, 14, "not-rcu")

	housekeeping := []int{8, 9, 24, 25}
	calls := make(map[int][]int)
	pin := func(pid int, cores []int, _ bool) error {
		calls[pid] = append([]int(nil), cores...)
		if pid == 12 {
			return fmt.Errorf("affinity rejected")
		}
		return nil
	}

	pinned, failed, err := pinHousekeepingKernelThreads(procRoot, housekeeping, false, pin)
	if err != nil {
		t.Fatalf("pinHousekeepingKernelThreads: %v", err)
	}
	if pinned != 2 || failed != 1 {
		t.Fatalf("pinned=%d failed=%d, want pinned=2 failed=1", pinned, failed)
	}
	if len(calls) != 3 {
		t.Fatalf("pin calls = %d, want 3", len(calls))
	}
	for _, pid := range []int{11, 12, 13} {
		if !reflect.DeepEqual(calls[pid], housekeeping) {
			t.Errorf("pid %d pinned to %v, want %v", pid, calls[pid], housekeeping)
		}
	}
	if _, ok := calls[14]; ok {
		t.Error("unrelated process should not be pinned")
	}
}

func TestPinHousekeepingKernelThreadsEmptyCPUs(t *testing.T) {
	called := false
	pin := func(int, []int, bool) error {
		called = true
		return nil
	}
	pinned, failed, err := pinHousekeepingKernelThreads(
		filepath.Join(t.TempDir(), "missing"), nil, false, pin)
	if err != nil || pinned != 0 || failed != 0 || called {
		t.Fatalf("empty housekeeping should be a no-op: pinned=%d failed=%d err=%v called=%v",
			pinned, failed, err, called)
	}
}

func TestHousekeepingCPUsForPinning(t *testing.T) {
	topo := domain.HostCPUTopology{
		Dies: []domain.CPUDie{
			{ID: 0, LogicalCPUs: []int{0, 1, 2, 3}},
			{ID: 1, LogicalCPUs: []int{4, 5, 6, 7}},
		},
	}

	t.Run("complement of pinned CPUs", func(t *testing.T) {
		pinning := domain.VCPUPinningGlobal{
			Enabled: true,
			Mappings: []domain.VCPUToHostMapping{
				{VCPUID: 0, HostCPUID: 0},
				{VCPUID: 1, HostCPUID: 4},
			},
		}
		got := housekeepingCPUsForPinning(pinning, topo)
		want := []int{1, 2, 3, 5, 6, 7}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("housekeeping = %v, want %v", got, want)
		}
	})

	t.Run("disabled pinning", func(t *testing.T) {
		pinning := domain.VCPUPinningGlobal{
			Enabled:  false,
			Mappings: []domain.VCPUToHostMapping{{VCPUID: 0, HostCPUID: 0}},
		}
		if got := housekeepingCPUsForPinning(pinning, topo); got != nil {
			t.Fatalf("housekeeping = %v, want nil", got)
		}
	})

	t.Run("all CPUs pinned", func(t *testing.T) {
		var mappings []domain.VCPUToHostMapping
		for cpu := 0; cpu < 8; cpu++ {
			mappings = append(mappings, domain.VCPUToHostMapping{VCPUID: cpu, HostCPUID: cpu})
		}
		pinning := domain.VCPUPinningGlobal{Enabled: true, Mappings: mappings}
		if got := housekeepingCPUsForPinning(pinning, topo); got != nil {
			t.Fatalf("housekeeping = %v, want nil when all CPUs pinned", got)
		}
	})

	t.Run("missing topology", func(t *testing.T) {
		pinning := domain.VCPUPinningGlobal{
			Enabled:  true,
			Mappings: []domain.VCPUToHostMapping{{VCPUID: 0, HostCPUID: 0}},
		}
		if got := housekeepingCPUsForPinning(pinning, domain.HostCPUTopology{}); got != nil {
			t.Fatalf("housekeeping = %v, want nil without topology", got)
		}
	})
}

func writeProcComm(t *testing.T, procRoot string, pid int, comm string) {
	t.Helper()
	dir := filepath.Join(procRoot, fmt.Sprintf("%d", pid))
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
}
