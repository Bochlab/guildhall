package main

import (
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"strings"
)

// limitMemory has Go collect sooner, rather than be killed, as Guildhall comes near the memory it was given: the limit of
// its container or service, or all of the machine's. Go reads neither by itself. GOMEMLIMIT, when set, stands. The rest
// is for what Go does not count, such as SQLite's own memory. Two releases with 60 MB of video while a class watches
// ran out of 1 GiB without this.
func limitMemory() {
	if os.Getenv("GOMEMLIMIT") == "" {
		self, _ := os.ReadFile("/proc/self/cgroup") // 0::/ in a container, 0::/system.slice/guildhall.service in a service
		_, at, _ := strings.Cut(strings.TrimSpace(string(self)), "0::")
		group, _ := os.ReadFile("/sys/fs/cgroup" + at + "/memory.max")
		info, _ := os.ReadFile("/proc/meminfo") // in an LXC container, what the container has
		if most := memoryGiven(string(group), string(info)); most < math.MaxInt64 {
			debug.SetMemoryLimit(most / 100 * 80)
		}
	}
}

// memoryGiven is the lower of a control group's memory.max and /proc/meminfo's MemTotal, in bytes.
func memoryGiven(group, info string) int64 {
	most, n := int64(math.MaxInt64), int64(0)
	if _, err := fmt.Sscan(group, &n); err == nil && n > 0 { // "max" when there is no limit
		most = n
	}
	for line := range strings.Lines(info) {
		if _, err := fmt.Sscanf(line, "MemTotal: %d kB", &n); err == nil && n > 0 {
			most = min(most, n<<10)
		}
	}
	return most
}
