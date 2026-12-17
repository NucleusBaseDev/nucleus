package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Machine load during e2e (AIO-16). The 1-minute load average is sampled
// while Playwright runs: when it passes the core count, check warns that
// failures may be timing and marks the timeouts that happened then. Windows
// has no load average, so there is neither warning nor mark there; the lock
// and the worker cap still apply.

// readLoad reads the 1-minute load average; false where there is none.
// Tests replace it.
var readLoad = systemLoad

// loadEvery is how often the load is sampled during e2e.
var loadEvery = 10 * time.Second

func systemLoad() (float64, bool) {
	switch runtime.GOOS {
	case "linux":
		raw, err := os.ReadFile("/proc/loadavg")
		if err != nil {
			return 0, false
		}
		return parseLoad(string(raw))
	case "darwin", "freebsd", "openbsd", "netbsd":
		raw, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
		if err != nil {
			return 0, false
		}
		return parseLoad(string(raw))
	}
	return 0, false
}

// parseLoad takes the first number of /proc/loadavg ("6.53 32.04 46.06 …")
// or sysctl vm.loadavg ("{ 6.53 32.04 46.06 }").
func parseLoad(s string) (float64, bool) {
	for _, f := range strings.Fields(s) {
		if v, err := strconv.ParseFloat(f, 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

type loadSample struct {
	at   time.Time
	load float64
}

// loadSampler records the load from start until stop.
type loadSampler struct {
	mu      sync.Mutex
	samples []loadSample
	done    chan struct{}
	wg      sync.WaitGroup
}

// sampleLoad takes a sample now and then every interval until stop.
func sampleLoad(read func() (float64, bool), every time.Duration) *loadSampler {
	s := &loadSampler{done: make(chan struct{})}
	take := func() {
		if v, ok := read(); ok {
			s.mu.Lock()
			s.samples = append(s.samples, loadSample{time.Now(), v})
			s.mu.Unlock()
		}
	}
	take()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-s.done:
				return
			case <-t.C:
				take()
			}
		}
	}()
	return s
}

// stop ends the sampling (once) and returns the samples.
func (s *loadSampler) stop() []loadSample {
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	s.wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.samples
}

// loadWarning is the warning for a run whose load passed the core count.
func loadWarning(samples []loadSample, cores int) (string, bool) {
	peak := 0.0
	for _, s := range samples {
		peak = max(peak, s.load)
	}
	if peak <= float64(cores) {
		return "", false
	}
	return fmt.Sprintf("the machine was loaded (load %.1f on %d cores); failures may be timing", peak, cores), true
}

// span is when one test attempt ran.
type span struct{ from, to time.Time }

// loadedDuring says whether a sample within every of the span passed the
// core count.
func loadedDuring(sp span, samples []loadSample, cores int, every time.Duration) bool {
	for _, s := range samples {
		if s.load > float64(cores) && !s.at.Before(sp.from.Add(-every)) && !s.at.After(sp.to.Add(every)) {
			return true
		}
	}
	return false
}

var timeoutError = regexp.MustCompile(`(?i)timeout|timed out`)

const underLoad = " (timeout under load)"

// markLoad warns when the run was loaded and marks the failures and flaky
// tests with a timeout that ran while it was.
func markLoad(s *summary, samples []loadSample, cores int, every time.Duration) {
	w, loaded := loadWarning(samples, cores)
	if s == nil || !loaded {
		return
	}
	hit := func(spans []span) bool {
		for _, sp := range spans {
			if loadedDuring(sp, samples, cores, every) {
				return true
			}
		}
		return false
	}
	for i := range s.failures {
		if hit(s.failures[i].timeouts) {
			s.failures[i].Title += underLoad
		}
	}
	for i := range s.flaky {
		if ft := &s.flaky[i]; hit(ft.timeouts) {
			ft.Title += underLoad
			if ft.warning < len(s.warnings) {
				s.warnings[ft.warning] += underLoad
			}
		}
	}
	s.warnings = append(s.warnings, w)
}

// e2eWorkers is the Playwright worker count: its default (half the cores),
// capped on Windows (BEN-77), lowered to what the load leaves free, and to
// crowdedWorkers for a small run while a full one holds the lock.
func e2eWorkers(goos string, cores int, load float64, haveLoad, crowded bool) int {
	n := max(1, cores/2)
	if goos == "windows" {
		n = min(n, windowsWorkers)
	}
	if haveLoad {
		n = min(n, max(minLoadedWorkers, int((float64(cores)-load)/2)))
	}
	if crowded {
		n = min(n, crowdedWorkers)
	}
	return max(1, n)
}

const (
	// minLoadedWorkers keeps a full run from crawling on one worker.
	minLoadedWorkers = 2
	// crowdedWorkers is a small `dev e2e <spec>` run's cap while a full run
	// holds the lock.
	crowdedWorkers = 2
)
