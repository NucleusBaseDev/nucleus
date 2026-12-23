package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// deadPID is the pid of a process that has ended.
func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

// livePID is the pid of a child process that runs until the test ends: a
// live process other than this one (the parent's pid isn't reliable on
// Windows, where it can have ended already).
func livePID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperSleep$")
	cmd.Env = append(os.Environ(), "DEV_TEST_SLEEP=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd.Process.Pid
}

// TestHelperSleep is livePID's child process; it does nothing in a normal run.
func TestHelperSleep(t *testing.T) {
	if os.Getenv("DEV_TEST_SLEEP") == "" {
		t.Skip("helper process for livePID")
	}
	time.Sleep(10 * time.Minute)
}

// waitFor polls until cond holds, failing the test after a few seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func writeLock(t *testing.T, dir string, r gateRun) {
	t.Helper()
	raw, _ := json.Marshal(r)
	writeFile(t, lockFile(dir), string(raw))
}

// syncBuffer is a bytes.Buffer safe to read while a goroutine writes it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestProcessAlive(t *testing.T) {
	if !processAlive(os.Getpid()) || !processAlive(livePID(t)) {
		t.Error("this process or a running child reported gone")
	}
	if processAlive(deadPID(t)) || processAlive(0) {
		t.Error("an ended process reported alive")
	}
}

// A second full e2e run waits for the first, printing one waiting line, and
// starts when the lock is released (AIO-16).
func TestE2ELockWaits(t *testing.T) {
	dir := t.TempDir()
	other := gateRun{Path: "/work/other", Command: "dev check", PID: livePID(t), Since: time.Now()}
	writeLock(t, dir, other)
	me := gateRun{Path: "/work/me", Command: "dev ship", PID: os.Getpid(), Since: time.Now()}

	var out syncBuffer
	got := make(chan error, 1)
	var release func()
	go func() {
		var err error
		release, err = takeE2ELock(dir, me, false, 5*time.Millisecond, &out)
		got <- err
	}()
	waitFor(t, "the waiting line", func() bool { return strings.Contains(out.String(), "waiting for e2e in ") })
	select {
	case err := <-got:
		t.Fatalf("took a held lock: %v", err)
	default:
	}
	if err := removeRetry(lockFile(dir)); err != nil { // the first run ends
		t.Fatal(err)
	}
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out.String(), "waiting for e2e in "); n != 1 || !strings.Contains(out.String(), "/work/other (dev check, pid ") {
		t.Errorf("output:\n%s", out.String())
	}
	if holder, ok := e2eLockHolder(dir, time.Now()); !ok || holder.Path != "/work/me" {
		t.Errorf("holder = %+v, %v", holder, ok)
	}
	release()
	if _, err := os.Stat(lockFile(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("lock left after release: %v", err)
	}
}

// A lock that can't be opened for a moment (Windows, while its removal is
// pending) is tried again; one that never can be is an error (AIO-71).
func TestE2ELockDenied(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder this user can't write to")
	}
	me := gateRun{Path: "/work/me", Command: "dev check", PID: os.Getpid(), Since: time.Now()}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := takeE2ELock(dir, me, true, time.Millisecond, io.Discard); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("a folder that stays read-only: %v", err)
	}
	restored := time.AfterFunc(100*time.Millisecond, func() { _ = os.Chmod(dir, 0o755) })
	defer restored.Stop()
	release, err := takeE2ELock(dir, me, true, time.Millisecond, io.Discard)
	if err != nil {
		t.Fatalf("denied for a moment: %v", err)
	}
	release()
}

// The lock passes from one run to a waiting one many times: on Windows CI
// each round can meet the moment its removal is pending (AIO-71).
func TestE2ELockHandover(t *testing.T) {
	dir := t.TempDir()
	// The waiting run reads the lock often, and on Windows a file being read
	// can't be removed or rewritten: keep trying.
	retry := func(do func() error) error {
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
			if err := do(); err == nil || time.Now().After(deadline) {
				return err
			}
		}
	}
	me := gateRun{Path: "/work/me", Command: "dev ship", PID: os.Getpid(), Since: time.Now()}
	other := gateRun{Path: "/work/other", Command: "dev check", PID: livePID(t), Since: time.Now()}
	for i := range 50 {
		raw, _ := json.Marshal(other)
		if err := retry(func() error { return os.WriteFile(lockFile(dir), raw, 0o644) }); err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
		got := make(chan error, 1)
		go func() {
			release, err := takeE2ELock(dir, me, false, time.Millisecond, io.Discard)
			if err == nil {
				release()
			}
			got <- err
		}()
		time.Sleep(2 * time.Millisecond)
		if err := retry(func() error { return os.Remove(lockFile(dir)) }); err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
		if err := <-got; err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
	}
}

// A lock left by a killed run, or older than any run, is taken over.
func TestE2ELockTakeover(t *testing.T) {
	me := gateRun{Path: "/work/me", Command: "dev check", PID: os.Getpid(), Since: time.Now()}
	ended := "taking over the e2e lock of a run that ended: "
	for name, c := range map[string]struct {
		held gateRun
		say  string
	}{
		"killed": {gateRun{Path: "/work/gone", Command: "dev check", PID: deadPID(t), Since: time.Now()}, ended},
		"old":    {gateRun{Path: "/work/old", Command: "dev e2e", PID: livePID(t), Since: time.Now().Add(-lockStaleAfter - time.Minute)}, ended},
		"own":    {gateRun{Path: "/work/me", Command: "dev check", PID: os.Getpid(), Since: time.Now()}, "taking back the e2e lock this process held: "},
	} {
		held := c.held
		dir := t.TempDir()
		writeLock(t, dir, held)
		var out bytes.Buffer
		release, err := takeE2ELock(dir, me, true, time.Millisecond, &out)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(out.String(), c.say+held.Path) || strings.Contains(out.String(), "waiting") {
			t.Errorf("%s: output %q", name, out.String())
		}
		release()
	}
}

// --no-wait stops with exit 3, naming the holder's path and command.
func TestE2ELockNoWait(t *testing.T) {
	dir := t.TempDir()
	writeLock(t, dir, gateRun{Path: "/work/other", Command: "dev ship", PID: livePID(t), Since: time.Now()})
	_, err := takeE2ELock(dir, gateRun{Path: "/work/me", Command: "dev check", PID: os.Getpid(), Since: time.Now()}, true, time.Millisecond, io.Discard)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "/work/other (dev ship, pid ") {
		t.Fatalf("err = %v", err)
	}

	// Through the check: the e2e gate stops, nothing fails, exit 3.
	root := t.TempDir()
	ran := false
	tasks := map[string][]task{
		"lint": {{label: "lint", run: func(string, io.Writer) error { return nil }}},
		"e2e":  {{label: "playwright", lock: true, run: func(string, io.Writer) error { ran = true; return nil }}},
	}
	var out bytes.Buffer
	err = runCheck(root, tasks, checkOptions{gates: []string{"lint", "e2e"}, logDir: filepath.Join(root, "logs"), lockDir: dir, command: "dev check", noWait: true}, &out)
	if !errors.Is(err, errStopped) || ran || strings.Contains(out.String(), "FAIL") {
		t.Fatalf("err = %v, ran = %v, output:\n%s", err, ran, out.String())
	}
	var stderr bytes.Buffer
	if code := exitCode("check", err, &stderr); code != 3 || !strings.Contains(stderr.String(), "/work/other (dev ship") {
		t.Errorf("exit %d: %s", code, stderr.String())
	}
}

// A run is listed while it runs; dev parallel prints it, marks the e2e lock
// holder, and drops runs that ended.
func TestGateRunsListed(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	since := time.Date(2026, 12, 18, 9, 30, 0, 0, time.Local)
	done, err := registerRun(dir, gateRun{Path: root, Command: "dev check", PID: os.Getpid(), Since: since})
	if err != nil {
		t.Fatal(err)
	}
	otherPID := livePID(t)
	other := gateRun{Path: "/work/other", Command: "dev ship", PID: otherPID, Since: since.Add(time.Minute)}
	raw, _ := json.Marshal(other)
	writeFile(t, filepath.Join(dir, "run-1.json"), string(raw))
	gone, _ := json.Marshal(gateRun{Path: "/work/gone", Command: "dev e2e", PID: deadPID(t), Since: since})
	writeFile(t, filepath.Join(dir, "run-2.json"), string(gone))
	writeLock(t, dir, other)

	var out bytes.Buffer
	if err := listGateRuns(dir, root, since.Add(time.Hour), &out); err != nil {
		t.Fatal(err)
	}
	want := "gate run (this checkout): " + root + " (dev check, pid " + strconv.Itoa(os.Getpid()) + ", since 09:30:00)\n" +
		"gate run: /work/other (dev ship, pid " + strconv.Itoa(otherPID) + ", since 09:31:00), running e2e\n"
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
	if _, err := os.Stat(filepath.Join(dir, "run-2.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("an ended run's file was kept")
	}
	done()
	if runs := gateRuns(dir, since.Add(time.Hour)); len(runs) != 1 || runs[0].Path != "/work/other" {
		t.Errorf("after done: %+v", runs)
	}
}

// Each Playwright run gets its own folder; the folders of runs whose
// process ended are removed, those of live runs kept (AIO-22).
func TestNewRunDir(t *testing.T) {
	root := t.TempDir()
	runs := filepath.Join(root, "test-results", "runs")
	dead := filepath.Join(runs, strconv.Itoa(deadPID(t))+"-20261217T000000Z")
	live := filepath.Join(runs, strconv.Itoa(livePID(t))+"-20261217T000000Z")
	writeFile(t, filepath.Join(dead, "playwright", "trace.zip"), "x")
	writeFile(t, filepath.Join(live, "playwright", "trace.zip"), "x")
	now := time.Date(2026, 12, 18, 1, 2, 3, 0, time.UTC)
	a, err := newRunDir(root, os.Getpid(), now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := newRunDir(root, os.Getpid(), now)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || filepath.Base(a) != strconv.Itoa(os.Getpid())+"-20261218T010203Z" {
		t.Errorf("run dirs %s and %s", a, b)
	}
	if _, err := os.Stat(dead); !errors.Is(err, os.ErrNotExist) {
		t.Error("an ended run's folder was kept")
	}
	if _, err := os.Stat(filepath.Join(live, "playwright", "trace.zip")); err != nil {
		t.Errorf("a live run's folder was touched: %v", err)
	}
}

func TestParseLoad(t *testing.T) {
	for in, want := range map[string]float64{"6.53 32.04 46.06 3/1200 999\n": 6.53, "{ 1.50 2.00 3.00 }\n": 1.5} {
		if got, ok := parseLoad(in); !ok || got != want {
			t.Errorf("parseLoad(%q) = %v, %v", in, got, ok)
		}
	}
	if _, ok := parseLoad(""); ok {
		t.Error("empty input parsed")
	}
}

// The workers follow the load and the lock.
func TestE2EWorkers(t *testing.T) {
	cases := []struct {
		goos              string
		cores             int
		load              float64
		haveLoad, crowded bool
		want              int
	}{
		{"darwin", 12, 0, true, false, 6},  // idle: Playwright's default
		{"darwin", 12, 6, true, false, 3},  // half the cores busy
		{"darwin", 12, 46, true, false, 2}, // overloaded: never below 2
		{"darwin", 12, 0, true, true, 2},   // a small run while the lock is held
		{"windows", 32, 0, false, false, 6},
		{"windows", 32, 0, false, true, 2},
		{"linux", 1, 0, false, false, 1},
	}
	for _, c := range cases {
		if got := e2eWorkers(c.goos, c.cores, c.load, c.haveLoad, c.crowded); got != c.want {
			t.Errorf("%+v: got %d", c, got)
		}
	}
}

// With an injected load reading: the sampler records it, check warns once
// the load passes the core count, and only timeouts while it did are marked.
func TestLoadWarning(t *testing.T) {
	var mu sync.Mutex
	load := 20.0
	read := func() (float64, bool) { mu.Lock(); defer mu.Unlock(); return load, true }
	s := sampleLoad(read, time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	samples := s.stop()
	if len(samples) < 2 || samples[0].load != 20 {
		t.Fatalf("samples = %+v", samples)
	}
	_ = s.stop() // a second stop is harmless

	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	samples = []loadSample{{t0, 2}, {t0.Add(10 * time.Second), 20}, {t0.Add(20 * time.Second), 3}}
	report := `{"suites":[{"title":"a.spec.ts","specs":[
	 {"title":"slow","file":"a.spec.ts","line":3,"tests":[{"projectName":"firefox","status":"unexpected","results":[
	  {"status":"timedOut","startTime":"2026-12-18T10:00:08Z","duration":4000,"error":{"message":"Test timeout of 30000ms exceeded."}}]}]},
	 {"title":"early","file":"a.spec.ts","line":9,"tests":[{"projectName":"firefox","status":"unexpected","results":[
	  {"status":"timedOut","startTime":"2026-12-17T09:00:00Z","duration":1000,"error":{"message":"Timed out 10000ms waiting for expect(locator).toBeVisible()"}}]}]},
	 {"title":"wrong","file":"a.spec.ts","line":12,"tests":[{"projectName":"firefox","status":"unexpected","results":[
	  {"status":"failed","startTime":"2026-12-18T10:00:09Z","duration":1000,"error":{"message":"expect(received).toBe(expected)"}}]}]},
	 {"title":"flaky","file":"a.spec.ts","line":20,"tests":[{"projectName":"desktop","status":"flaky","results":[
	  {"status":"timedOut","startTime":"2026-12-18T10:00:11Z","duration":2000,"error":{"message":"locator.click: Timeout 10000ms exceeded."}},
	  {"status":"passed"}]}]}
	]}],"stats":{"expected":0,"unexpected":3,"flaky":1}}`
	sum, err := parsePlaywright([]byte(report), "web/e2e/", "")
	if err != nil {
		t.Fatal(err)
	}
	markLoad(sum, samples, 8, 10*time.Second)
	titles := []string{sum.failures[0].Title, sum.failures[1].Title, sum.failures[2].Title}
	if !strings.HasSuffix(titles[0], "slow"+underLoad) || strings.Contains(titles[1], underLoad) || strings.Contains(titles[2], underLoad) {
		t.Errorf("titles = %q", titles)
	}
	if len(sum.warnings) != 2 || !strings.HasSuffix(sum.warnings[0], "flaky"+underLoad) ||
		sum.warnings[1] != "the machine was loaded (load 20.0 on 8 cores); failures may be timing" {
		t.Errorf("warnings = %q", sum.warnings)
	}

	// Through the check: one WARN e2e line.
	root := t.TempDir()
	tasks := map[string][]task{"e2e": {{label: "playwright", run: func(string, io.Writer) error { return nil },
		report: func(string, []byte) (*summary, error) {
			s := &summary{counts: "e2e: 1 passed"}
			markLoad(s, samples, 8, 10*time.Second)
			return s, nil
		}}}}
	var out bytes.Buffer
	if err := runCheck(root, tasks, checkOptions{gates: []string{"e2e"}, logDir: filepath.Join(root, "logs")}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "WARN e2e: the machine was loaded (load 20.0 on 8 cores); failures may be timing\n") {
		t.Errorf("output:\n%s", out.String())
	}

	// Below the core count: nothing.
	quiet := &summary{}
	markLoad(quiet, []loadSample{{t0, 7.9}}, 8, time.Second)
	if len(quiet.warnings) != 0 {
		t.Errorf("quiet warnings = %q", quiet.warnings)
	}
}
