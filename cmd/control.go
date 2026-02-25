package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nano-claw/aisle9/internal/fandango"
)

// RunState holds the live state of a long-running command.
// Atomic counters are written by workers and read by the socket handler.
type RunState struct {
	Command   string
	StartTime time.Time

	// Status counters
	ItemsTotal atomic.Int32
	ItemsDone  atomic.Int32
	Errors     atomic.Int32

	// Worker management
	MaxWorkers atomic.Int32
	Active     atomic.Int32

	// Runtime-adjustable parameters
	TimeoutSec       atomic.Int32
	DelayMinMs       atomic.Int32
	DelayMaxMs       atomic.Int32
	SameMovieDelayMs atomic.Int32

	// Control
	Draining atomic.Bool
	StopFeed chan struct{}
	CancelFn context.CancelFunc

	// Dynamic worker spawning
	SpawnWorkerFn func(id int)
	mu            sync.Mutex
	nextWorkerID  int
	clients       []*fandango.Client

	stopOnce sync.Once
}

type statusResponse struct {
	Command          string `json:"command"`
	RunningFor       string `json:"running_for"`
	ItemsTotal       int32  `json:"items_total"`
	ItemsDone        int32  `json:"items_done"`
	Errors           int32  `json:"errors"`
	WorkersActive    int32  `json:"workers_active"`
	WorkersMax       int32  `json:"workers_max"`
	TimeoutSec       int32  `json:"timeout_sec"`
	DelayMinMs       int32  `json:"delay_min_ms"`
	DelayMaxMs       int32  `json:"delay_max_ms"`
	SameMovieDelayMs int32  `json:"same_movie_delay_ms"`
	BytesFetched     string `json:"bytes_fetched"`
}

// RegisterClient adds a client to the active set so ctl can push delay changes.
func (rs *RunState) RegisterClient(cl *fandango.Client) {
	rs.mu.Lock()
	rs.clients = append(rs.clients, cl)
	rs.mu.Unlock()
}

// DeregisterClient removes a client from the active set.
func (rs *RunState) DeregisterClient(cl *fandango.Client) {
	rs.mu.Lock()
	for i, c := range rs.clients {
		if c == cl {
			rs.clients = append(rs.clients[:i], rs.clients[i+1:]...)
			break
		}
	}
	rs.mu.Unlock()
}

// BytesFetched returns the total bytes fetched across all registered clients.
func (rs *RunState) BytesFetched() int64 {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	var total int64
	for _, cl := range rs.clients {
		total += cl.BytesFetched.Load()
	}
	return total
}

// ListenAndServeCtx starts a Unix domain socket server at socketPath.
// It accepts one command per connection, dispatches it, writes the response,
// and closes the connection. Shuts down when ctx is cancelled.
func (rs *RunState) ListenAndServeCtx(ctx context.Context, socketPath string) {
	os.Remove(socketPath)

	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return
	}

	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	defer os.Remove(socketPath)

	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go rs.handleConn(conn)
	}
}

func (rs *RunState) handleConn(conn net.Conn) {
	defer conn.Close()

	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return
	}
	line := strings.TrimSpace(scanner.Text())

	response := rs.dispatch(line)
	fmt.Fprintln(conn, response)
}

func (rs *RunState) dispatch(line string) string {
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return "error: empty command"
	}

	switch parts[0] {
	case "stop":
		return rs.handleStop()
	case "stop-now":
		return rs.handleStopNow()
	case "set-workers":
		if len(parts) != 2 {
			return "error: usage: set-workers N"
		}
		return rs.handleSetWorkers(parts[1])
	case "set-timeout":
		if len(parts) != 2 {
			return "error: usage: set-timeout N"
		}
		return rs.handleSetTimeout(parts[1])
	case "set-delay":
		if len(parts) != 3 {
			return "error: usage: set-delay MIN MAX"
		}
		return rs.handleSetDelay(parts[1], parts[2])
	case "set-same-movie-delay":
		if len(parts) != 2 {
			return "error: usage: set-same-movie-delay MS"
		}
		return rs.handleSetSameMovieDelay(parts[1])
	case "status":
		return rs.handleStatus()
	default:
		return fmt.Sprintf("error: unknown command %q", parts[0])
	}
}

func (rs *RunState) handleStop() string {
	active := rs.Active.Load()
	rs.Draining.Store(true)
	rs.stopOnce.Do(func() {
		close(rs.StopFeed)
	})
	return fmt.Sprintf("draining, %d workers finishing", active)
}

func (rs *RunState) handleStopNow() string {
	rs.CancelFn()
	return "cancelled"
}

func (rs *RunState) handleSetWorkers(nStr string) string {
	n, err := strconv.Atoi(nStr)
	if err != nil || n < 1 {
		return "error: workers must be a positive integer"
	}

	if rs.SpawnWorkerFn == nil {
		return "not supported for " + rs.Command
	}

	old := rs.MaxWorkers.Load()
	rs.MaxWorkers.Store(int32(n))

	if int32(n) > old {
		rs.mu.Lock()
		for i := int32(0); i < int32(n)-rs.Active.Load(); i++ {
			rs.nextWorkerID++
			rs.SpawnWorkerFn(rs.nextWorkerID)
		}
		rs.mu.Unlock()
	}

	return fmt.Sprintf("workers: %d → %d", old, n)
}

func (rs *RunState) handleSetTimeout(nStr string) string {
	n, err := strconv.Atoi(nStr)
	if err != nil || n < 1 {
		return "error: timeout must be a positive integer"
	}
	old := rs.TimeoutSec.Swap(int32(n))
	return fmt.Sprintf("timeout: %d → %d", old, n)
}

func (rs *RunState) handleSetDelay(minStr, maxStr string) string {
	min, err := strconv.Atoi(minStr)
	if err != nil || min < 1 {
		return "error: min must be a positive integer"
	}
	max, err := strconv.Atoi(maxStr)
	if err != nil || max < min {
		return "error: max must be >= min"
	}

	oldMin := rs.DelayMinMs.Swap(int32(min))
	oldMax := rs.DelayMaxMs.Swap(int32(max))

	rs.mu.Lock()
	for _, cl := range rs.clients {
		cl.SetDelays(min, max)
	}
	rs.mu.Unlock()

	return fmt.Sprintf("delay: %d-%d → %d-%d", oldMin, oldMax, min, max)
}

func (rs *RunState) handleSetSameMovieDelay(msStr string) string {
	n, err := strconv.Atoi(msStr)
	if err != nil || n < 0 {
		return "error: delay must be a non-negative integer"
	}
	old := rs.SameMovieDelayMs.Swap(int32(n))
	return fmt.Sprintf("same-movie-delay: %d → %d ms", old, n)
}

func (rs *RunState) handleStatus() string {
	s := statusResponse{
		Command:          rs.Command,
		RunningFor:       time.Since(rs.StartTime).Round(time.Second).String(),
		ItemsTotal:       rs.ItemsTotal.Load(),
		ItemsDone:        rs.ItemsDone.Load(),
		Errors:           rs.Errors.Load(),
		WorkersActive:    rs.Active.Load(),
		WorkersMax:       rs.MaxWorkers.Load(),
		TimeoutSec:       rs.TimeoutSec.Load(),
		DelayMinMs:       rs.DelayMinMs.Load(),
		DelayMaxMs:       rs.DelayMaxMs.Load(),
		SameMovieDelayMs: rs.SameMovieDelayMs.Load(),
		BytesFetched:     formatBytes(rs.BytesFetched()),
	}
	b, _ := json.Marshal(s)
	return string(b)
}

func formatBytes(n int64) string {
	if n == 0 {
		return "0 B"
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
		tb = 1024 * gb
	)
	switch {
	case n >= tb:
		return fmt.Sprintf("%.1f TB", float64(n)/float64(tb))
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
