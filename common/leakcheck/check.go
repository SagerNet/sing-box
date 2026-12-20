package leakcheck

import (
	"bytes"
	"iter"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	C "github.com/sagernet/sing-box/constant"
)

const (
	ReasonStop       = "stop"
	ReasonStartError = "start_error"
)

var currentSession atomic.Uint64

func CurrentSession() uint64 {
	return currentSession.Load()
}

type Result struct {
	Session    uint64
	Reason     string
	StartedAt  time.Time
	StoppedAt  time.Time
	CheckedAt  time.Time
	Goroutines []string
}

type ReporterFactory func() func(Result)

type Check struct {
	session   uint64
	startedAt time.Time
	baseline  map[uint64]struct{}
}

func (c *Check) Start() {
	if c.session != 0 {
		return
	}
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

func (c *Check) Finish(reason string, newReporter ReporterFactory) {
	if c.session == 0 {
		return
	}
	baseline := c.baseline
	result := Result{
		Session:   c.session,
		Reason:    reason,
		StartedAt: c.startedAt,
		StoppedAt: time.Now(),
	}
	*c = Check{}
	if baseline == nil {
		return
	}
	candidates := make(map[uint64]struct{})
	for id, stack := range stacks(Dump(maxSnapshotSize)) {
		if _, existed := baseline[id]; !existed && !ignore(stack) {
			candidates[id] = struct{}{}
		}
	}
	if len(candidates) == 0 || result.Session != CurrentSession() {
		return
	}
	report := newReporter()
	time.AfterFunc(C.FatalStopTimeout, func() {
		result.CheckedAt = time.Now()
		for id, stack := range stacks(Dump(maxSnapshotSize)) {
			if _, watching := candidates[id]; watching && !ignore(stack) {
				result.Goroutines = append(result.Goroutines, string(stack))
			}
		}
		if len(result.Goroutines) > 0 {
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
