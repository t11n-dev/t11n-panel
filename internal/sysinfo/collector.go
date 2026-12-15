package sysinfo

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// Point is one sample of the realtime charts.
type Point struct {
	T       int64   `json:"t"`
	CPU     float64 `json:"cpu"`
	Mem     float64 `json:"mem"`
	RxRate  float64 `json:"rx"`
	TxRate  float64 `json:"tx"`
	ReadBps float64 `json:"rd"`
	WritBps float64 `json:"wr"`
}

// Collector samples the host only while someone is watching: an idle panel
// does no work at all, which matters on a 512 MB VPS.
type Collector struct {
	mu       sync.Mutex
	interval time.Duration
	history  []Point
	latest   Stats
	lastSeen time.Time
	running  bool
	prevNet  [2]uint64
	prevDisk [2]uint64
	prevT    time.Time
}

const historyLen = 90 // 3 minutes at 2s

func NewCollector() *Collector { return &Collector{interval: 2 * time.Second} }

// Snapshot marks the collector as watched and returns current data.
func (c *Collector) Snapshot(ctx context.Context) (Stats, []Point) {
	c.mu.Lock()
	c.lastSeen = time.Now()
	start := !c.running
	c.running = true
	c.mu.Unlock()
	if start {
		c.sample(ctx)
		go c.loop()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.latest, append([]Point(nil), c.history...)
}

func (c *Collector) loop() {
	t := time.NewTicker(c.interval)
	defer t.Stop()
	for range t.C {
		c.mu.Lock()
		idle := time.Since(c.lastSeen) > 20*time.Second
		if idle {
			c.running = false
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
		c.sample(context.Background())
	}
}

func (c *Collector) sample(ctx context.Context) {
	s := GetStats(ctx)
	var rd, wr uint64
	if io, err := disk.IOCountersWithContext(ctx); err == nil {
		for _, d := range io {
			rd += d.ReadBytes
			wr += d.WriteBytes
		}
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	p := Point{T: now.Unix(), CPU: s.CPUPercent, Mem: s.Mem.Percent}
	if !c.prevT.IsZero() {
		dt := now.Sub(c.prevT).Seconds()
		if dt > 0 && s.NetRx >= c.prevNet[0] && s.NetTx >= c.prevNet[1] {
			p.RxRate = float64(s.NetRx-c.prevNet[0]) / dt
			p.TxRate = float64(s.NetTx-c.prevNet[1]) / dt
		}
		if dt > 0 && rd >= c.prevDisk[0] && wr >= c.prevDisk[1] {
			p.ReadBps = float64(rd-c.prevDisk[0]) / dt
			p.WritBps = float64(wr-c.prevDisk[1]) / dt
		}
	}
	c.prevNet = [2]uint64{s.NetRx, s.NetTx}
	c.prevDisk = [2]uint64{rd, wr}
	c.prevT = now
	c.latest = s
	c.history = append(c.history, p)
	if len(c.history) > historyLen {
		c.history = c.history[len(c.history)-historyLen:]
	}
}

type Proc struct {
	PID     int32   `json:"pid"`
	Name    string  `json:"name"`
	User    string  `json:"user"`
	CPU     float64 `json:"cpu"`
	Mem     float32 `json:"mem"`
	RSS     uint64  `json:"rss"`
	Cmdline string  `json:"cmd"`
}

// Processes returns the top n processes by CPU, then memory.
func Processes(ctx context.Context, n int) ([]Proc, error) {
	ps, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, err
	}
	res := make([]Proc, 0, len(ps))
	for _, p := range ps {
		name, err := p.NameWithContext(ctx)
		if err != nil {
			continue
		}
		pr := Proc{PID: p.Pid, Name: name}
		pr.CPU, _ = p.CPUPercentWithContext(ctx)
		pr.Mem, _ = p.MemoryPercentWithContext(ctx)
		if mi, err := p.MemoryInfoWithContext(ctx); err == nil {
			pr.RSS = mi.RSS
		}
		pr.User, _ = p.UsernameWithContext(ctx)
		if cl, err := p.CmdlineWithContext(ctx); err == nil {
			if len(cl) > 300 {
				cl = cl[:300]
			}
			pr.Cmdline = cl
		}
		res = append(res, pr)
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].CPU != res[j].CPU {
			return res[i].CPU > res[j].CPU
		}
		return res[i].RSS > res[j].RSS
	})
	if len(res) > n {
		res = res[:n]
	}
	return res, nil
}

// Listening returns listening TCP ports with their PIDs (best effort).
type Listen struct {
	Port uint32 `json:"port"`
	Addr string `json:"addr"`
	PID  int32  `json:"pid"`
}

func ListeningPorts(ctx context.Context) []Listen {
	cs, err := net.ConnectionsWithContext(ctx, "tcp")
	if err != nil {
		return nil
	}
	seen := map[uint32]bool{}
	var res []Listen
	for _, c := range cs {
		if c.Status == "LISTEN" && !seen[c.Laddr.Port] {
			seen[c.Laddr.Port] = true
			res = append(res, Listen{Port: c.Laddr.Port, Addr: c.Laddr.IP, PID: c.Pid})
		}
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Port < res[j].Port })
	return res
}
