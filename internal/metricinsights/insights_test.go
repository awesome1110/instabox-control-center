package metricinsights

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"instabox.local/controlcenter/internal/metricseries"
)

func ptr(v float64) *float64 { return &v }

func TestAnalyzeDetectsRisingCPUAndForecastsThreshold(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	samples := make([]metricseries.Sample, 6)
	for i, value := range []float64{30, 34, 38, 42, 46, 50} {
		samples[i] = metricseries.Sample{Timestamp: now.Add(time.Duration(i-5) * time.Minute), HasTimestamp: true, CPUUsedPct: ptr(value)}
	}
	report := Analyze(samples, 80, 90, now)
	if !report.CPU.Available || !report.CPU.TrendAvailable || report.CPU.Trend != "RISING" {
		t.Fatalf("expected rising CPU trend, got %+v", report.CPU)
	}
	if !report.CPU.ForecastReady || report.CPU.ForecastMinutes <= 0 || report.CPU.ForecastMinutes > 24*60 {
		t.Fatalf("expected bounded threshold forecast, got %+v", report.CPU)
	}
	if report.CPU.Count != 6 || report.CPU.Peak != 50 || report.CPU.Average != 40 {
		t.Fatalf("unexpected summary statistics: %+v", report.CPU)
	}
}

func TestAnalyzeRequiresTimestampedSamplesForTrend(t *testing.T) {
	samples := []metricseries.Sample{
		{CPUUsedPct: ptr(20)}, {CPUUsedPct: ptr(30)}, {CPUUsedPct: ptr(40)}, {CPUUsedPct: ptr(50)},
	}
	report := Analyze(samples, 85, 90, time.Now())
	if report.CPU.TrendAvailable || report.CPU.ForecastReady || !strings.Contains(report.CPU.ForecastReason, "timestamps") {
		t.Fatalf("must not infer time trend without provider timestamps: %+v", report.CPU)
	}
}

func TestAnalyzeDoesNotForecastInsufficientSamplesOrFallingTrend(t *testing.T) {
	now := time.Now().UTC()
	short := []metricseries.Sample{{Timestamp: now.Add(-time.Minute), HasTimestamp: true, CPUUsedPct: ptr(20)}, {Timestamp: now, HasTimestamp: true, CPUUsedPct: ptr(50)}}
	if got := Analyze(short, 85, 90, now).CPU; got.ForecastReady || got.TrendAvailable {
		t.Fatalf("two samples must not create forecast: %+v", got)
	}
	falling := make([]metricseries.Sample, 5)
	for i, value := range []float64{80, 70, 60, 50, 40} {
		falling[i] = metricseries.Sample{Timestamp: now.Add(time.Duration(i-4) * time.Minute), HasTimestamp: true, CPUUsedPct: ptr(value)}
	}
	if got := Analyze(falling, 85, 90, now).CPU; got.ForecastReady || got.Trend != "FALLING" {
		t.Fatalf("falling trend must not forecast threshold arrival: %+v", got)
	}
}

func TestAnalyzeMemoryRequiresValidUsedAndTotal(t *testing.T) {
	now := time.Now().UTC()
	samples := []metricseries.Sample{
		{Timestamp: now.Add(-3 * time.Minute), HasTimestamp: true, MemUsedBytes: ptr(50), MemTotalBytes: ptr(100)},
		{Timestamp: now.Add(-2 * time.Minute), HasTimestamp: true, MemUsedBytes: ptr(60), MemTotalBytes: ptr(100)},
		{Timestamp: now.Add(-time.Minute), HasTimestamp: true, MemUsedBytes: ptr(70)},
		{Timestamp: now, HasTimestamp: true, MemUsedBytes: ptr(150), MemTotalBytes: ptr(100)},
	}
	got := Analyze(samples, 85, 90, now).Memory
	if !got.Available || got.Count != 2 || got.Current != 60 {
		t.Fatalf("missing or implausible memory totals must be excluded: %+v", got)
	}
}

func TestAnalyzeClampsFutureSampleAgeAndForecastHorizon(t *testing.T) {
	now := time.Now().UTC()
	samples := []metricseries.Sample{
		{Timestamp: now.Add(-3 * time.Minute), HasTimestamp: true, CPUUsedPct: ptr(98)},
		{Timestamp: now.Add(-2 * time.Minute), HasTimestamp: true, CPUUsedPct: ptr(98.5)},
		{Timestamp: now.Add(-time.Minute), HasTimestamp: true, CPUUsedPct: ptr(99)},
		{Timestamp: now.Add(time.Minute), HasTimestamp: true, CPUUsedPct: ptr(99.5)},
	}
	report := Analyze(samples, 100, 90, now)
	if report.LatestSampleAge < 0 {
		t.Fatalf("future timestamp age should clamp to zero: %s", report.LatestSampleAge)
	}
	if report.CPU.ForecastReady && report.CPU.ForecastMinutes > 24*60 {
		t.Fatalf("forecast exceeded 24-hour horizon: %+v", report.CPU)
	}
}

func TestWriteCSVContainsOnlyApprovedMetricFields(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	samples := []metricseries.Sample{{Timestamp: now, HasTimestamp: true, CPUUsedPct: ptr(12.5), MemUsedBytes: ptr(25), MemTotalBytes: ptr(100)}}
	var out bytes.Buffer
	if err := WriteCSV(&out, samples); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"timestamp_utc", "cpu_used_pct", "memory_used_pct", "12.5", "25", "100", "25.00"} {
		if !strings.Contains(text, want) {
			t.Fatalf("CSV missing %q: %s", want, text)
		}
	}
	for _, forbidden := range []string{"api_key", "private_key", "credential", "payload", "path"} {
		if strings.Contains(strings.ToLower(text), forbidden) {
			t.Fatalf("CSV unexpectedly contains forbidden field %q", forbidden)
		}
	}
}
