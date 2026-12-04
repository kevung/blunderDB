package document

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// The pages of a scanned document are read several at once, each by a
// worker holding its page's images and rasters while it reads it.
const (
	// workerMemory is what a worker adds to the process at most: some
	// 500 MB measured on the heaviest pages of the corpus (JPEG 2000 and
	// JBIG2 at 360 dpi), with room.
	workerMemory = 600 << 20
	// memoryReserve is left to the rest of the application (window, base,
	// the relevé being built) before any worker is counted.
	memoryReserve = 2 << 30
	// maxWorkers bounds the workers whatever the machine. Measured on 8
	// cores, four read a JPEG book 2.5 times as fast as one and a JPEG 2000
	// book, whose decoder is already parallel, 2.4 times; six gain another
	// 15 % for half as much memory again.
	maxWorkers = 4
)

// WorkersEnv names the environment variable that sets the number of
// workers, overriding DefaultWorkers (1 reads one page at a time).
const WorkersEnv = "BLUNDERDB_DOCUMENT_WORKERS"

// DefaultWorkers is how many pages are read at once when AnalyzeOptions
// says nothing: the variable WorkersEnv when it holds a positive number;
// otherwise half the processors (the image decoders already use them all),
// as many as the available memory holds after a reserve, at most
// maxWorkers, at least one.
func DefaultWorkers() int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(WorkersEnv))); err == nil && v > 0 {
		return min(v, 64)
	}
	n := min(runtime.GOMAXPROCS(0)/2, maxWorkers)
	if avail, ok := availableMemory(); ok {
		n = min(n, int((avail-memoryReserve)/workerMemory))
	}
	return max(n, 1)
}

func (o AnalyzeOptions) workers() int {
	if o.Workers > 0 {
		return o.Workers
	}
	return DefaultWorkers()
}

// availableMemory is the memory the system can still give, from
// /proc/meminfo; false where it cannot be read.
func availableMemory() (int64, bool) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "MemAvailable:"); ok {
			kb, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
			return kb << 10, err == nil
		}
	}
	return 0, false
}
