package monitor

import (
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
)

type Stats struct {
	CPUPercent    float64 `json:"cpuPercent"`
	RAMUsedMB     float64 `json:"ramUsedMB"`
	RAMTotalMB    float64 `json:"ramTotalMB"`
	NetSentBps    float64 `json:"netSentBps"`
	NetRecvBps    float64 `json:"netRecvBps"`
	ActiveStreams int     `json:"activeStreams"`
}

// Collector polls system stats on an interval and computes network
// throughput as a delta between samples (net.IOCounters gives cumulative
// totals, not instantaneous rate).
type Collector struct {
	lastSent, lastRecv uint64
	lastSampleAt       time.Time
	activeStreams      *int32 // pointer to a counter maintained by the stream handler
}

func NewCollector(activeStreams *int32) *Collector {
	return &Collector{lastSampleAt: time.Now(), activeStreams: activeStreams}
}

func (c *Collector) Sample() (Stats, error) {
	cpuPercents, err := cpu.Percent(0, false)
	if err != nil {
		return Stats{}, err
	}
	var cpuPct float64
	if len(cpuPercents) > 0 {
		cpuPct = cpuPercents[0]
	}

	vmem, err := mem.VirtualMemory()
	if err != nil {
		return Stats{}, err
	}

	ioCounters, err := net.IOCounters(false)
	var sentBps, recvBps float64
	if err == nil && len(ioCounters) > 0 {
		now := time.Now()
		elapsed := now.Sub(c.lastSampleAt).Seconds()
		if elapsed > 0 && c.lastSent > 0 {
			sentBps = float64(ioCounters[0].BytesSent-c.lastSent) / elapsed
			recvBps = float64(ioCounters[0].BytesRecv-c.lastRecv) / elapsed
		}
		c.lastSent = ioCounters[0].BytesSent
		c.lastRecv = ioCounters[0].BytesRecv
		c.lastSampleAt = now
	}

	var active int
	if c.activeStreams != nil {
		active = int(*c.activeStreams)
	}

	return Stats{
		CPUPercent:    cpuPct,
		RAMUsedMB:     float64(vmem.Used) / 1024 / 1024,
		RAMTotalMB:    float64(vmem.Total) / 1024 / 1024,
		NetSentBps:    sentBps,
		NetRecvBps:    recvBps,
		ActiveStreams: active,
	}, nil
}
