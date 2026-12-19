package libbox

import "strings"

// Leave headroom for native allocations and overlapping scenario generations.
// This is a GC target for the tunnel only, not a process limit imposed by iOS.
const appleNESoftMemoryLimitBytes int64 = 32 << 20

func applyAppleNEMemoryLimit(envValue string, setLimit func(int64) int64) bool {
	if strings.TrimSpace(envValue) != "" || setLimit == nil {
		return false
	}
	setLimit(appleNESoftMemoryLimitBytes)
	return true
}
