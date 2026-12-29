package metricseries

import (
	"testing"
	"time"
)

func TestParseProviderSampleFields(t *testing.T) {
	raw := []byte(`{"samples":[
		{"timestamp":"2026-12-13T10:00:00Z","cpuUsedPct":12.5,"cpuCount":4,"memUsed":1073741824,"memTotal":8589934592,"diskTotal":21474836480},
		{"timestamp":"2026-12-13T10:00:30Z","cpuUsedPct":25,"cpuCount":4,"memUsed":2147483648,"memTotal":8589934592,"diskTotal":21474836480}
	]}`)
	samples, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 samples, got %d", len(samples))
	}
	if !samples[0].HasTimestamp || !samples[0].Timestamp.Equal(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("timestamp not parsed: %+v", samples[0])
	}
	if samples[0].CPUUsedPct == nil || *samples[0].CPUUsedPct != 12.5 {
		t.Fatalf("cpuUsedPct not parsed: %+v", samples[0])
	}
	if samples[1].MemUsedBytes == nil || *samples[1].MemUsedBytes != 2147483648 {
		t.Fatalf("memUsed not parsed as bytes: %+v", samples[1])
	}
	if samples[0].MemTotalBytes == nil || *samples[0].MemTotalBytes != 8589934592 {
		t.Fatalf("memTotal not parsed: %+v", samples[0])
	}
	if samples[0].DiskTotalBytes == nil || samples[0].DiskReadBytes != nil || samples[0].DiskWriteBytes != nil {
		t.Fatalf("disk capacity must not be misrepresented as disk I/O: %+v", samples[0])
	}
}

func TestParseWrappedNetworkAndDiskIOSamples(t *testing.T) {
	raw := []byte(`{"data":{"samples":[
		{"timestamp":1797156000000,"cpu":{"usedPct":5},"memory":{"used":1024,"total":4096},"network":{"egressBytes":900,"ingressBytes":300},"disk":{"readBytes":700,"writeBytes":500}},
		{"timestamp":1797156030000,"cpu":{"usedPct":8},"memory":{"used":2048,"total":4096},"network":{"egressBytes":1200,"ingressBytes":400},"disk":{"readBytes":800,"writeBytes":600}}
	]}}`)
	samples, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("expected 2 wrapped samples, got %d", len(samples))
	}
	last := samples[1]
	if last.CPUUsedPct == nil || *last.CPUUsedPct != 8 || last.MemUsedBytes == nil || *last.MemUsedBytes != 2048 {
		t.Fatalf("nested CPU/memory fields not parsed: %+v", last)
	}
	if last.NetworkEgressBytes == nil || *last.NetworkEgressBytes != 1200 || last.NetworkIngressBytes == nil || *last.NetworkIngressBytes != 400 {
		t.Fatalf("network fields not parsed: %+v", last)
	}
	if last.DiskReadBytes == nil || *last.DiskReadBytes != 800 || last.DiskWriteBytes == nil || *last.DiskWriteBytes != 600 {
		t.Fatalf("disk I/O fields not parsed: %+v", last)
	}
}

func TestParseSortsFullyTimestampedSamplesOldestFirst(t *testing.T) {
	raw := []byte(`[{"timestamp":"2026-12-13T10:01:00Z","cpuUsedPct":2},{"timestamp":"2026-12-13T10:00:00Z","cpuUsedPct":1}]`)
	samples, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 || *samples[0].CPUUsedPct != 1 {
		t.Fatalf("samples not sorted oldest first: %+v", samples)
	}
}

func TestParseDoesNotInventMetrics(t *testing.T) {
	samples, err := Parse([]byte(`{"samples":[{"timestamp":"2026-12-13T10:00:00Z","diskTotal":21474836480}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 0 {
		t.Fatalf("capacity-only response must not be shown as a time-series metric: %+v", samples)
	}
}

func TestParseInvalidJSON(t *testing.T) {
	if _, err := Parse([]byte(`{broken`)); err == nil {
		t.Fatal("expected invalid JSON to fail")
	}
}
