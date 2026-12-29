// Package metricinsights derives descriptive statistics and short-horizon
// trend estimates from provider-returned metric samples. It never polls the
// provider, persists raw telemetry, or initiates lifecycle actions.
package metricinsights

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"time"

	"instabox.local/controlcenter/internal/metricseries"
)

const (
	minimumTrendSamples = 4
	minimumTrendSpan    = 90 * time.Second
	maximumForecast     = 24 * time.Hour
)

type MetricSummary struct {
	Available       bool
	Count           int
	Current         float64
	Average         float64
	Peak            float64
	Minimum         float64
	Delta           float64
	SlopePerMinute  float64
	Trend           string
	TrendAvailable  bool
	ForecastMinutes float64
	ForecastAt      time.Time
	ForecastReady   bool
	ThresholdPct    float64
	ForecastReason  string
}

type Report struct {
	SampleCount      int
	TimestampedCount int
	Span             time.Duration
	LatestSampleAge  time.Duration
	HasTimestamps    bool
	CPU              MetricSummary
	Memory           MetricSummary
}

type observation struct {
	at    time.Time
	value float64
	timed bool
}

// Analyze summarizes CPU and memory utilization from the supplied samples.
// Memory utilization is computed only when both provider-used and
// provider-total byte fields are present and internally plausible.
func Analyze(samples []metricseries.Sample, cpuThreshold, memoryThreshold float64, now time.Time) Report {
	report := Report{SampleCount: len(samples)}
	if now.IsZero() {
		now = time.Now()
	}
	cpu := make([]observation, 0, len(samples))
	memory := make([]observation, 0, len(samples))
	allTimed := len(samples) > 0
	for _, sample := range samples {
		if !sample.HasTimestamp {
			allTimed = false
		}
		if sample.HasTimestamp {
			report.TimestampedCount++
		}
		if sample.CPUUsedPct != nil && finite(*sample.CPUUsedPct) && *sample.CPUUsedPct >= 0 && *sample.CPUUsedPct <= 100 {
			cpu = append(cpu, observation{at: sample.Timestamp, value: *sample.CPUUsedPct, timed: sample.HasTimestamp})
		}
		if sample.MemUsedBytes != nil && sample.MemTotalBytes != nil && finite(*sample.MemUsedBytes) && finite(*sample.MemTotalBytes) && *sample.MemTotalBytes > 0 && *sample.MemUsedBytes >= 0 && *sample.MemUsedBytes <= *sample.MemTotalBytes {
			pct := (*sample.MemUsedBytes / *sample.MemTotalBytes) * 100
			memory = append(memory, observation{at: sample.Timestamp, value: pct, timed: sample.HasTimestamp})
		}
	}
	report.HasTimestamps = allTimed
	if allTimed {
		report.TimestampedCount = len(samples)
	}
	if report.TimestampedCount > 0 {
		latest := time.Time{}
		oldest := time.Time{}
		for _, sample := range samples {
			if !sample.HasTimestamp {
				continue
			}
			if oldest.IsZero() || sample.Timestamp.Before(oldest) {
				oldest = sample.Timestamp
			}
			if latest.IsZero() || sample.Timestamp.After(latest) {
				latest = sample.Timestamp
			}
		}
		if !oldest.IsZero() && !latest.IsZero() && !latest.Before(oldest) {
			report.Span = latest.Sub(oldest)
			report.LatestSampleAge = now.Sub(latest)
			if report.LatestSampleAge < 0 {
				report.LatestSampleAge = 0
			}
		}
	}
	report.CPU = summarize(cpu, cpuThreshold, now)
	report.Memory = summarize(memory, memoryThreshold, now)
	return report
}

func summarize(values []observation, threshold float64, now time.Time) MetricSummary {
	out := MetricSummary{ThresholdPct: threshold, Trend: "INSUFFICIENT DATA", ForecastReason: "Need at least four timestamped samples spanning 90 seconds."}
	if len(values) == 0 {
		out.ForecastReason = "No valid provider samples are available for this metric."
		return out
	}
	// Use chronological order whenever all observations carry timestamps.
	allTimed := true
	for _, item := range values {
		if !item.timed {
			allTimed = false
			break
		}
	}
	if allTimed {
		sort.SliceStable(values, func(i, j int) bool { return values[i].at.Before(values[j].at) })
	}
	out.Available = true
	out.Count = len(values)
	out.Current = values[len(values)-1].value
	out.Minimum = values[0].value
	out.Peak = values[0].value
	sum := 0.0
	for _, item := range values {
		sum += item.value
		if item.value < out.Minimum {
			out.Minimum = item.value
		}
		if item.value > out.Peak {
			out.Peak = item.value
		}
	}
	out.Average = sum / float64(len(values))
	out.Delta = out.Current - values[0].value
	if !allTimed {
		out.ForecastReason = "Provider timestamps are missing; no time-based trend or forecast is calculated."
		return out
	}
	if len(values) < minimumTrendSamples {
		return out
	}
	span := values[len(values)-1].at.Sub(values[0].at)
	if span < minimumTrendSpan {
		out.ForecastReason = "Samples span less than 90 seconds; trend is not yet reliable."
		return out
	}
	// Fit the latest 20 points to avoid an old regime dominating a recent trend.
	fit := values
	if len(fit) > 20 {
		fit = fit[len(fit)-20:]
	}
	slope, ok := linearSlopePerMinute(fit)
	if !ok {
		out.ForecastReason = "Timestamps do not provide a usable time range."
		return out
	}
	out.SlopePerMinute = slope
	out.TrendAvailable = true
	switch {
	case slope > 0.05:
		out.Trend = "RISING"
	case slope < -0.05:
		out.Trend = "FALLING"
	default:
		out.Trend = "STABLE"
	}
	if threshold <= 0 || threshold > 100 {
		out.ForecastReason = "No valid alert threshold is configured."
		return out
	}
	if out.Current >= threshold {
		out.ForecastReason = "Current value is already at or above the configured threshold."
		return out
	}
	if slope <= 0.05 {
		out.ForecastReason = "Recent trend is not rising; no threshold arrival estimate is shown."
		return out
	}
	minutes := (threshold - out.Current) / slope
	if !finite(minutes) || minutes <= 0 || minutes > maximumForecast.Minutes() {
		out.ForecastReason = "A linear estimate does not reach the threshold within the 24-hour display horizon."
		return out
	}
	out.ForecastReady = true
	out.ForecastMinutes = minutes
	out.ForecastAt = now.Add(time.Duration(minutes * float64(time.Minute)))
	out.ForecastReason = "Straight-line estimate from recent provider samples; not a guarantee or an automated action."
	return out
}

func linearSlopePerMinute(values []observation) (float64, bool) {
	if len(values) < minimumTrendSamples {
		return 0, false
	}
	base := values[0].at
	if base.IsZero() {
		return 0, false
	}
	meanX, meanY := 0.0, 0.0
	xs := make([]float64, len(values))
	for i, item := range values {
		if !item.timed || item.at.IsZero() {
			return 0, false
		}
		x := item.at.Sub(base).Minutes()
		xs[i] = x
		meanX += x
		meanY += item.value
	}
	meanX /= float64(len(values))
	meanY /= float64(len(values))
	numerator, denominator := 0.0, 0.0
	for i, item := range values {
		dx := xs[i] - meanX
		numerator += dx * (item.value - meanY)
		denominator += dx * dx
	}
	if denominator <= 0 {
		return 0, false
	}
	slope := numerator / denominator
	return slope, finite(slope)
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

// WriteCSV exports only provider-returned samples and derived CPU/memory
// percentages. It intentionally excludes credentials, paths and raw payloads.
func WriteCSV(w io.Writer, samples []metricseries.Sample) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"timestamp_utc", "cpu_used_pct", "memory_used_bytes", "memory_total_bytes", "memory_used_pct", "network_egress_bytes", "network_ingress_bytes", "disk_read_bytes", "disk_write_bytes"}); err != nil {
		return err
	}
	for _, sample := range samples {
		row := []string{"", number(sample.CPUUsedPct), number(sample.MemUsedBytes), number(sample.MemTotalBytes), "", number(sample.NetworkEgressBytes), number(sample.NetworkIngressBytes), number(sample.DiskReadBytes), number(sample.DiskWriteBytes)}
		if sample.HasTimestamp {
			row[0] = sample.Timestamp.UTC().Format(time.RFC3339Nano)
		}
		if sample.MemUsedBytes != nil && sample.MemTotalBytes != nil && finite(*sample.MemUsedBytes) && finite(*sample.MemTotalBytes) && *sample.MemTotalBytes > 0 && *sample.MemUsedBytes >= 0 && *sample.MemUsedBytes <= *sample.MemTotalBytes {
			row[4] = strconv.FormatFloat((*sample.MemUsedBytes / *sample.MemTotalBytes * 100), 'f', 2, 64)
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("write metrics CSV: %w", err)
	}
	return nil
}

func number(value *float64) string {
	if value == nil || !finite(*value) {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}
