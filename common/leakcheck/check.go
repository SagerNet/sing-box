package leakcheck

import (
	"bytes"
	"iter"
	"math"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	C "github.com/sagernet/sing-box/constant"
)

const (
	ReasonStop         = "stop"
	ReasonStartError   = "start_error"
	ReasonCloseTimeout = "close_timeout"
)

var currentSession atomic.Uint64

func CurrentSession() uint64 {
	return currentSession.Load()
}

type Result struct {
	Session          uint64
	Reason           string
	StartedAt        time.Time
	ClosingAt        time.Time
	StoppedAt        time.Time
	CheckedAt        time.Time
	Stacks           []byte
	Configuration    []byte
	LeakedGoroutines int
}

type ReporterFactory func() func(Result)

type Check struct {
	session       uint64
	startedAt     time.Time
	baseline      map[uint64]struct{}
	newReporter   ReporterFactory
	closeWatched  bool
	Configuration []byte
}

func (c *Check) Start(newReporter ReporterFactory) {
	c.closeWatched = false
	c.Configuration = nil
	if c.session != 0 || newReporter == nil {
		return
	}
	c.newReporter = newReporter
	c.session = currentSession.Add(1)
	c.startedAt = time.Now()
	dump := Dump(maxSnapshotSize)
	if dump == nil {
		return
	}
	c.baseline = make(map[uint64]struct{})
	for id := range stacks(dump) {
		c.baseline[id] = struct{}{}
	}
}

func (c *Check) WatchClose() func() {
	if c == nil || c.session == 0 || c.closeWatched {
		return func() {}
	}
	c.closeWatched = true
	result := Result{
		Session:       c.session,
		Reason:        ReasonCloseTimeout,
		StartedAt:     c.startedAt,
		ClosingAt:     time.Now(),
		Configuration: c.Configuration,
	}
	report := c.newReporter()
	timer := time.AfterFunc(C.StopTimeout, func() {
		result.CheckedAt = time.Now()
		result.Stacks = Dump(math.MaxInt)
		report(result)
	})
	return func() {
		if timer.Stop() {
			c.closeWatched = false
		}
	}
}

func (c *Check) Finish(reason string) {
	if c == nil || c.session == 0 {
		return
	}
	check := *c
	*c = Check{}
	if check.baseline == nil || check.closeWatched {
		return
	}
	result := Result{
		Session:   check.session,
		Reason:    reason,
		StartedAt: check.startedAt,
		StoppedAt: time.Now(),
	}
	candidates := make(map[uint64]struct{})
	for id, stack := range stacks(Dump(maxSnapshotSize)) {
		if _, existed := check.baseline[id]; !existed && !ignore(stack) {
			candidates[id] = struct{}{}
		}
	}
	if len(candidates) == 0 || result.Session != CurrentSession() {
		return
	}
	report := check.newReporter()
	time.AfterFunc(C.StopTimeout, func() {
		result.CheckedAt = time.Now()
		var leaked [][]byte
		for id, stack := range stacks(Dump(maxSnapshotSize)) {
			if _, watching := candidates[id]; watching && !ignore(stack) {
				leaked = append(leaked, stack)
			}
		}
		if len(leaked) > 0 {
			result.Stacks = bytes.Join(leaked, []byte("\n\n"))
			result.LeakedGoroutines = len(leaked)
			report(result)
		}
	})
}

const maxSnapshotSize = 4 << 20

func Dump(limit int) []byte {
	for size := min(limit, max(64<<10, runtime.NumGoroutine()*2048)); ; size = min(limit, size*2) {
		buffer := make([]byte, size)
		n := runtime.Stack(buffer, true)
		if n < size {
			return buffer[:n]
		}
		if size == limit {
			return nil
		}
	}
}

func stacks(dump []byte) iter.Seq2[uint64, []byte] {
	return func(yield func(uint64, []byte) bool) {
		for stack := range bytes.SplitSeq(dump, []byte("\n\n")) {
			header, found := bytes.CutPrefix(stack, []byte("goroutine "))
			if !found {
				continue
			}
			number, _, _ := bytes.Cut(header, []byte(" "))
			id, err := strconv.ParseUint(string(number), 10, 64)
			if err == nil && !yield(id, stack) {
				return
			}
		}
	}
}

func ignore(stack []byte) bool {
	_, creator, _ := bytes.Cut(stack, []byte("\ncreated by "))
	return bytes.HasPrefix(creator, []byte("google.golang.org/grpc")) ||
		bytes.HasPrefix(creator, []byte("github.com/tailscale/go-winio.")) ||
		bytes.HasPrefix(creator, []byte("github.com/sagernet/sing-box/daemon.(*StartedService).followInstance ")) ||
		bytes.HasPrefix(creator, []byte("github.com/sagernet/sing-box/experimental/libbox.(*CommandClient).")) ||
		bytes.Contains(stack, []byte("\ngithub.com/sagernet/sing-box/common/leakcheck.")) ||
		bytes.Contains(stack, []byte("stack unavailable")) ||
		bytes.Contains(stack, []byte("\nos/signal.")) ||
		bytes.Contains(stack, []byte("\nruntime.ensureSigM(")) ||
		bytes.Contains(stack, []byte("\nruntime/trace.")) ||
		bytes.Contains(stack, []byte("\nruntime.goexit(")) && bytes.Contains(stack, []byte("[syscall"))
}
