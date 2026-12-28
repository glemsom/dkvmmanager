package vm

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/glemsom/dkvmmanager/internal/domain"
)

const procFSRoot = "/proc"

// kernelThread represents a single host kernel thread discovered via /proc.
type kernelThread struct {
	PID  int
	Comm string
}

// housekeepingCPUsForPinning returns the host CPUs reserved for the host
// (i.e. the complement of the CPUs pinned to guest vCPUs). It returns nil when
// vCPU pinning is disabled or no housekeeping CPUs can be computed.
func housekeepingCPUsForPinning(pinning domain.VCPUPinningGlobal, hostTopo domain.HostCPUTopology) []int {
	if !pinning.Enabled || len(pinning.Mappings) == 0 {
		return nil
	}
	cpuList := buildHousekeepingCPUList(pinning.Mappings, hostTopo)
	if cpuList == "" {
		return nil
	}
	cpus, err := ParseCPUList(cpuList)
	if err != nil {
		return nil
	}
	return cpus
}

// isRCUKernelThreadName reports whether comm is the name of a Linux RCU
// housekeeping kernel thread. With rcu_nocbs= the kernel creates offloaded
// callback/grace-period kthreads named rcuop/N and rcuog/N (older kernels use
// rcuoN or rcuo/N). Global RCU workers are named rcu_* (e.g. rcu_preempt,
// rcu_tasks_kthread, rcu_exp_gp_kthread_worker).
func isRCUKernelThreadName(comm string) bool {
	if comm == "" {
		return false
	}
	if strings.HasPrefix(comm, "rcu_") {
		return true
	}
	if strings.HasPrefix(comm, "rcuop/") {
		return isDigits(strings.TrimPrefix(comm, "rcuop/"))
	}
	if strings.HasPrefix(comm, "rcuog/") {
		return isDigits(strings.TrimPrefix(comm, "rcuog/"))
	}
	if strings.HasPrefix(comm, "rcuo") {
		rest := strings.TrimPrefix(comm, "rcuo")
		rest = strings.TrimPrefix(rest, "/")
		return isDigits(rest)
	}
	return false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// findRCUKernelThreads scans procRoot for RCU housekeeping kernel threads.
// Processes that disappear during the scan are ignored.
func findRCUKernelThreads(procRoot string) ([]kernelThread, error) {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", procRoot, err)
	}

	var threads []kernelThread
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		commBytes, err := os.ReadFile(filepath.Join(procRoot, entry.Name(), "comm"))
		if err != nil {
			continue
		}
		comm := strings.TrimSpace(string(commBytes))
		if !isRCUKernelThreadName(comm) {
			continue
		}
		threads = append(threads, kernelThread{PID: pid, Comm: comm})
	}

	sort.Slice(threads, func(i, j int) bool {
		return threads[i].PID < threads[j].PID
	})
	return threads, nil
}

// pinThreadFunc matches PinThreadToCores and allows tests to inject a fake.
type pinThreadFunc func(pid int, cores []int, debugMode bool) error

// PinHousekeepingKernelThreads pins host RCU housekeeping kernel threads to
// the given housekeeping CPUs. It returns the number of threads pinned and the
// number whose affinity could not be changed. An error is returned only if
// /proc could not be scanned; per-thread affinity failures are counted and
// logged.
func PinHousekeepingKernelThreads(housekeeping []int, debugMode bool) (pinned, failed int, err error) {
	if len(housekeeping) == 0 {
		return 0, 0, nil
	}
	return pinHousekeepingKernelThreads(procFSRoot, housekeeping, debugMode, PinThreadToCores)
}

func pinHousekeepingKernelThreads(procRoot string, housekeeping []int, debugMode bool, pin pinThreadFunc) (pinned, failed int, err error) {
	if len(housekeeping) == 0 {
		return 0, 0, nil
	}

	threads, err := findRCUKernelThreads(procRoot)
	if err != nil {
		return 0, 0, err
	}

	for _, t := range threads {
		if err := pin(t.PID, housekeeping, debugMode); err != nil {
			failed++
			log.Printf("[WARN] housekeeping pinning: failed to pin %s (PID %d) to CPUs %v: %v",
				t.Comm, t.PID, housekeeping, err)
			continue
		}
		pinned++
		if debugMode {
			log.Printf("[DEBUG] housekeeping pinning: %s (PID %d) -> CPUs %v",
				t.Comm, t.PID, housekeeping)
		}
	}

	return pinned, failed, nil
}
