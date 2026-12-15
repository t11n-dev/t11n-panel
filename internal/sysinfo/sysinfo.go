// Package sysinfo reads host metrics. It needs no root, so it runs in the panel.
package sysinfo

import (
	"context"
	"runtime"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
)

type Info struct {
	Hostname        string `json:"hostname"`
	OS              string `json:"os"`
	Platform        string `json:"platform"`
	PlatformVersion string `json:"platform_version"`
	Kernel          string `json:"kernel"`
	Arch            string `json:"arch"`
	CPUModel        string `json:"cpu_model"`
	CPUCores        int    `json:"cpu_cores"`
	BootTime        uint64 `json:"boot_time"`
}

type Usage struct {
	Total   uint64  `json:"total"`
	Used    uint64  `json:"used"`
	Percent float64 `json:"percent"`
}

type Stats struct {
	CPUPercent float64    `json:"cpu_percent"`
	Load       [3]float64 `json:"load"`
	Mem        Usage      `json:"mem"`
	Swap       Usage      `json:"swap"`
	Disk       Usage      `json:"disk"`
	NetRx      uint64     `json:"net_rx"`
	NetTx      uint64     `json:"net_tx"`
	Uptime     uint64     `json:"uptime"`
}

func GetInfo(ctx context.Context) (Info, error) {
	h, err := host.InfoWithContext(ctx)
	if err != nil {
		return Info{}, err
	}
	i := Info{
		Hostname: h.Hostname, OS: h.OS, Platform: h.Platform, PlatformVersion: h.PlatformVersion,
		Kernel: h.KernelVersion, Arch: runtime.GOARCH, BootTime: h.BootTime,
	}
	if cs, err := cpu.InfoWithContext(ctx); err == nil && len(cs) > 0 {
		i.CPUModel = cs[0].ModelName
	}
	i.CPUCores, _ = cpu.CountsWithContext(ctx, true)
	return i, nil
}

// GetStats is best effort: a failing probe leaves its field at zero.
func GetStats(ctx context.Context) Stats {
	var s Stats
	// interval 0 compares with the previous call, so it never blocks.
	if p, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(p) > 0 {
		s.CPUPercent = p[0]
	}
	if l, err := load.AvgWithContext(ctx); err == nil {
		s.Load = [3]float64{l.Load1, l.Load5, l.Load15}
	}
	if m, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		s.Mem = Usage{m.Total, m.Used, m.UsedPercent}
	}
	if m, err := mem.SwapMemoryWithContext(ctx); err == nil {
		s.Swap = Usage{m.Total, m.Used, m.UsedPercent}
	}
	if d, err := disk.UsageWithContext(ctx, "/"); err == nil {
		s.Disk = Usage{d.Total, d.Used, d.UsedPercent}
	}
	if n, err := net.IOCountersWithContext(ctx, false); err == nil && len(n) > 0 {
		s.NetRx, s.NetTx = n[0].BytesRecv, n[0].BytesSent
	}
	s.Uptime, _ = host.UptimeWithContext(ctx)
	return s
}
