package main

import (
	"fmt"
	"instabox.local/controlcenter/internal/core"
	"instabox.local/controlcenter/internal/intelligence"
	"instabox.local/controlcenter/internal/metricinsights"
	"instabox.local/controlcenter/internal/metricseries"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

const metricsPollInterval = 30 * time.Second

type metricChartPoint struct {
	X, Y float64
}

type metricChartSeries struct {
	Name   string
	Color  uint32
	Points []metricChartPoint
}

func (a *UI) cancelMetricsRequest() {
	if a.metricsCancel != nil {
		a.metricsCancel()
		a.metricsCancel = nil
	}
}

// metricsMonitorTick is deliberately visibility-scoped. The provider metrics
// endpoint is queried only while the Metrics page is active and the app is
// the visible foreground window. Leaving the page, switching apps, hiding to
// tray or minimizing pauses future requests; returning starts with one fresh read.
func (a *UI) metricsMonitorTick(h uintptr) {
	visible := call(u, "IsWindowVisible", h) != 0 && call(u, "IsIconic", h) == 0 && call(u, "GetForegroundWindow") == h
	if a.page != "VPS metrics" || !visible {
		a.metricsPollingActive = false
		a.metricsNextPoll = time.Time{}
		a.cancelMetricsRequest()
		return
	}
	state, _ := a.e.Snapshot()
	m, ok := core.Find(state, a.selected)
	if !ok || m.Demo || m.State != "RUNNING" {
		a.metricsPollingActive = false
		a.metricsNextPoll = time.Time{}
		if ok && !m.Demo && m.State != "RUNNING" {
			a.metricsError = ""
		}
		a.cancelMetricsRequest()
		return
	}
	if !a.metricsPollingActive {
		a.metricsPollingActive = true
		a.metricsNextPoll = time.Time{}
	}
	if a.metricsBusy {
		return
	}
	needsRead := a.metricsMachine != m.ID || a.metricsLoadedSince != a.metricsSince || a.metricsRaw == "" || a.metricsNextPoll.IsZero() || !time.Now().Before(a.metricsNextPoll)
	if needsRead {
		a.loadMetrics(m.ID, a.metricsSince)
	}
}

func (a *UI) metrics(s core.State, x, y, w int) {
	p := a.palette
	m, ok := core.Find(s, a.selected)
	if !ok || m.Demo {
		a.panel(x, y, w, 112)
		a.glyphCentered(x+14, y+12, 38, 30, 24, 0xE9D2, p.accent)
		a.text(x+62, y+10, w-76, 28, 17, true, p.fg, "Provider resource metrics")
		a.text(x+62, y+42, w-76, 42, 12, false, p.muted, "Select a machine in All machines, then return here. Metrics are read-only and do not wake paused machines.")
		a.button(x+62, y+78, 142, 28, "Choose VPS", true, func() { a.page = "VPS management"; a.scroll = 0 })
		a.pageContentBottom = y + 120
		return
	}

	// Compact monitor header and time-range controls mirror the provider's
	// one-hour / one-day chart layout.
	headerH := 104
	a.panel(x, y, w, headerH)
	a.glyphCentered(x+12, y+10, 34, 32, 22, 0xE9D2, p.accent)
	a.text(x+54, y+8, max(180, w-388), 26, 17, true, p.fg, m.Name+" · Resource metrics")
	a.text(x+54, y+35, max(180, w-388), 20, 11, false, p.muted, "Provider host telemetry · "+core.AccountName(s, m.Account)+" · "+m.State)
	if w >= 760 {
		buttonX := x + w - 332
		a.button(buttonX, y+10, 52, 29, "1h", a.metricsSince == time.Hour, func() { a.loadMetrics(m.ID, time.Hour) })
		a.button(buttonX+58, y+10, 58, 29, "24h", a.metricsSince == 24*time.Hour, func() { a.loadMetrics(m.ID, 24*time.Hour) })
		a.button(buttonX+122, y+10, 100, 29, "Refresh now", false, func() { a.loadMetrics(m.ID, a.metricsSince) })
		a.button(buttonX+228, y+10, 92, 29, "Change VPS", false, func() { a.page = "VPS management"; a.scroll = 0 })
	} else {
		a.button(x+14, y+67, 52, 27, "1h", a.metricsSince == time.Hour, func() { a.loadMetrics(m.ID, time.Hour) })
		a.button(x+72, y+67, 58, 27, "24h", a.metricsSince == 24*time.Hour, func() { a.loadMetrics(m.ID, 24*time.Hour) })
		a.button(x+136, y+67, 100, 27, "Refresh now", false, func() { a.loadMetrics(m.ID, a.metricsSince) })
		a.button(x+242, y+67, 92, 27, "Change VPS", false, func() { a.page = "VPS management"; a.scroll = 0 })
	}
	y += headerH + 9

	status := "LIVE · refreshes every 30s while this monitor is in front"
	statusColor := p.green
	if m.State != "RUNNING" {
		status = "NOT SAMPLING · VPS is " + m.State + "; host metrics are available while running"
		statusColor = p.muted
	} else if !a.metricsPollingActive {
		status = "PAUSED · bring this monitor to the front to resume"
		statusColor = p.muted
	} else if a.metricsBusy {
		status = "UPDATING · retrieving provider samples…"
		statusColor = p.accent
	} else if !a.metricsLastUpdated.IsZero() {
		status = "LIVE · last updated " + a.metricsLastUpdated.Local().Format("15:04:05") + " · next refresh in " + shortCountdown(time.Until(a.metricsNextPoll))
	}
	a.statusPill(x, y, min(w, 430), 27, status, statusColor)
	if a.metricsError != "" {
		a.panel(x, y+34, w, 46)
		a.glyphCentered(x+8, y+40, 24, 30, 16, 0xE7BA, p.red)
		a.text(x+38, y+35, w-50, 44, 11, false, p.red, "Metrics request failed: "+a.metricsError)
		y += 84
	} else {
		y += 38
	}

	var samples []metricseries.Sample
	if a.metricsMachine == m.ID && a.metricsLoadedSince == a.metricsSince && a.metricsRaw != "" {
		parsed, err := metricseries.Parse([]byte(a.metricsRaw))
		if err != nil {
			a.panel(x, y, w, 42)
			a.text(x+12, y+4, w-24, 34, 11, false, p.red, "Could not parse provider metrics response: "+err.Error())
			y += 50
		} else {
			samples = parsed
		}
	}

	resourceAlerts := a.evaluateResourceAlerts(m, samples, s.Intelligence)
	if len(resourceAlerts) > 0 {
		labels := make([]string, 0, len(resourceAlerts))
		for _, alert := range resourceAlerts {
			labels = append(labels, fmt.Sprintf("%s %.0f%% (threshold %.0f%%)", alert.Resource, alert.CurrentPct, alert.ThresholdPct))
		}
		a.panel(x, y, w, 42)
		a.glyphCentered(x+8, y+5, 24, 30, 17, 0xE7BA, p.amber)
		a.text(x+38, y+4, w-50, 34, 11, true, p.amber, "Resource threshold: "+strings.Join(labels, " · "))
		y += 50
	}

	if len(samples) == 0 && !a.metricsBusy && a.metricsError == "" {
		emptySummary := "No provider samples are available for this VPS and time range yet."
		if m.State != "RUNNING" {
			emptySummary = "The VPS is not running; host sampling resumes after provider state returns to RUNNING."
		}
		a.text(x, y, w, 20, 10, false, p.muted, emptySummary)
		y += 24
	}

	settings := s.Intelligence
	if settings.CPUWarningPct == 0 || settings.MemoryWarningPct == 0 {
		settings = core.DefaultIntelligenceSettings()
	}
	insights := metricinsights.Analyze(samples, float64(settings.CPUWarningPct), float64(settings.MemoryWarningPct), time.Now())
	insightH := 136
	if w < 760 {
		insightH = 204
	}
	a.panel(x, y, w, insightH)
	a.text(x+12, y+5, max(140, w-190), 20, 13, true, p.fg, "Resource trend insights")
	a.text(x+12, y+23, max(140, w-190), 16, 9, false, p.muted, "Descriptive statistics and cautious estimates from provider-returned samples")
	if len(samples) > 0 {
		a.button(x+w-154, y+7, 142, 27, "Export samples CSV", false, func() {
			a.exportMetricSamples(m, samples)
		})
	}
	cardY := y + 42
	if w >= 760 {
		cardGap := 10
		cardW := (w - 36 - cardGap) / 2
		a.metricInsightCard(x+12, cardY, cardW, 68, "CPU", insights.CPU)
		a.metricInsightCard(x+24+cardW, cardY, cardW, 68, "Memory", insights.Memory)
	} else {
		cardW := w - 24
		a.metricInsightCard(x+12, cardY, cardW, 64, "CPU", insights.CPU)
		a.metricInsightCard(x+12, cardY+68, cardW, 64, "Memory", insights.Memory)
	}
	metaY := y + insightH - 18
	meta := fmt.Sprintf("%d provider samples", insights.SampleCount)
	if insights.TimestampedCount > 0 {
		meta += " · span " + insights.Span.Round(time.Second).String() + " · latest " + insights.LatestSampleAge.Round(time.Second).String() + " ago"
		if insights.TimestampedCount < insights.SampleCount {
			meta += " · some samples lack timestamps"
		}
	} else if insights.SampleCount > 0 {
		meta += " · provider timestamps unavailable; time trends disabled"
	}
	a.text(x+12, metaY, w-24, 15, 8, false, p.muted, meta)
	y += insightH + 10

	gap := 12
	columns := 2
	if w < 760 {
		columns = 1
	}
	chartW := (w - gap*(columns-1)) / columns
	// The page never scrolls: the charts take whatever height is left.
	rowsOfCharts := 2
	if columns == 1 {
		rowsOfCharts = 4
	}
	chartH := max(70, (a.h-34-8-y-30-gap*(rowsOfCharts-1))/rowsOfCharts)
	cpuSeries := []metricChartSeries{{Name: "CPU", Color: p.accent, Points: samplePoints(samples, a.metricsSince, func(s metricseries.Sample) *float64 { return s.CPUUsedPct })}}
	memorySeries := []metricChartSeries{{Name: "Used", Color: p.accent, Points: samplePoints(samples, a.metricsSince, func(s metricseries.Sample) *float64 { return s.MemUsedBytes })}}
	networkSeries := []metricChartSeries{
		{Name: "Egress", Color: p.accent, Points: samplePoints(samples, a.metricsSince, func(s metricseries.Sample) *float64 { return s.NetworkEgressBytes })},
		{Name: "Ingress", Color: p.green, Points: samplePoints(samples, a.metricsSince, func(s metricseries.Sample) *float64 { return s.NetworkIngressBytes })},
	}
	diskSeries := []metricChartSeries{
		{Name: "Read", Color: p.accent, Points: samplePoints(samples, a.metricsSince, func(s metricseries.Sample) *float64 { return s.DiskReadBytes })},
		{Name: "Write", Color: p.green, Points: samplePoints(samples, a.metricsSince, func(s metricseries.Sample) *float64 { return s.DiskWriteBytes })},
	}
	memoryMax := 0.0
	for i := len(samples) - 1; i >= 0; i-- {
		if samples[i].MemTotalBytes != nil && *samples[i].MemTotalBytes > 0 {
			memoryMax = *samples[i].MemTotalBytes
			break
		}
	}
	if memoryMax <= 0 {
		memoryMax = float64(m.MemoryMiB) * 1024 * 1024
	}
	if memoryMax <= 0 {
		memoryMax = maxPointValue(memorySeries)
	}
	memoryMax = niceMetricMax(memoryMax)
	networkMax := niceMetricMax(maxPointValue(networkSeries))
	diskMax := niceMetricMax(maxPointValue(diskSeries))

	a.metricSplineChart(x, y, chartW, chartH, "CPU", "%", "No CPU samples were returned for this window.", samples, cpuSeries, 100, func(v float64) string { return fmt.Sprintf("%.0f%%", v) }, a.metricsSince)
	a.metricSplineChart(x+chartW+gap, y, chartW, chartH, "Memory", "GiB", "No memory samples were returned for this window.", samples, memorySeries, memoryMax, formatMetricGiB, a.metricsSince)
	y += chartH + gap
	if columns == 2 {
		a.metricSplineChart(x, y, chartW, chartH, "Network", "Bytes", "The provider reports egress as usage totals, not per-sample points.", samples, networkSeries, networkMax, formatMetricBytes, a.metricsSince)
		a.metricSplineChart(x+chartW+gap, y, chartW, chartH, "Disk I/O", "Bytes", "The provider reports disk capacity, not read/write I/O samples.", samples, diskSeries, diskMax, formatMetricBytes, a.metricsSince)
	} else {
		a.metricSplineChart(x, y, chartW, chartH, "Network", "Bytes", "The provider reports egress as usage totals, not per-sample points.", samples, networkSeries, networkMax, formatMetricBytes, a.metricsSince)
		y += chartH + gap
		a.metricSplineChart(x, y, chartW, chartH, "Disk I/O", "Bytes", "The provider reports disk capacity, not read/write I/O samples.", samples, diskSeries, diskMax, formatMetricBytes, a.metricsSince)
	}
	y += chartH + 8
	a.text(x, y, w, 20, 10, false, p.muted, "Host samples every 30 s · CPU is time over allocated vCPUs · no values are fabricated · paused VPS are never woken by metrics requests.")
	y += 22
	a.pageContentBottom = y
}

func samplePoints(samples []metricseries.Sample, since time.Duration, get func(metricseries.Sample) *float64) []metricChartPoint {
	points := make([]metricChartPoint, 0, len(samples))
	now := time.Now()
	start := now.Add(-since)
	for i, sample := range samples {
		value := get(sample)
		if value == nil {
			continue
		}
		x := 1.0
		if sample.HasTimestamp && since > 0 {
			x = float64(sample.Timestamp.Sub(start)) / float64(since)
			if x < 0 {
				x = 0
			}
			if x > 1 {
				x = 1
			}
		} else if len(samples) > 1 {
			x = float64(i) / float64(len(samples)-1)
		}
		points = append(points, metricChartPoint{X: x, Y: *value})
	}
	return downsampleMetricPoints(points, 240)
}

// downsampleMetricPoints preserves each bucket's minimum and maximum so short
// spikes remain visible in 24-hour charts without making every repaint process
// thousands of GDI points.
func downsampleMetricPoints(points []metricChartPoint, maxPoints int) []metricChartPoint {
	if maxPoints < 4 || len(points) <= maxPoints {
		return points
	}
	buckets := max(1, (maxPoints-2)/2)
	out := make([]metricChartPoint, 0, maxPoints)
	out = append(out, points[0])
	interior := len(points) - 2
	for bucket := 0; bucket < buckets; bucket++ {
		start := 1 + bucket*interior/buckets
		end := 1 + (bucket+1)*interior/buckets
		if end <= start {
			continue
		}
		minIndex, maxIndex := start, start
		for i := start + 1; i < end; i++ {
			if points[i].Y < points[minIndex].Y {
				minIndex = i
			}
			if points[i].Y > points[maxIndex].Y {
				maxIndex = i
			}
		}
		if minIndex == maxIndex {
			out = append(out, points[minIndex])
		} else if minIndex < maxIndex {
			out = append(out, points[minIndex], points[maxIndex])
		} else {
			out = append(out, points[maxIndex], points[minIndex])
		}
	}
	out = append(out, points[len(points)-1])
	return out
}

func maxPointValue(series []metricChartSeries) float64 {
	maxValue := 0.0
	for _, line := range series {
		for _, point := range line.Points {
			if point.Y > maxValue {
				maxValue = point.Y
			}
		}
	}
	return maxValue
}

func niceMetricMax(value float64) float64 {
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 1
	}
	power := math.Pow(10, math.Floor(math.Log10(value)))
	for _, factor := range []float64{1, 2, 5, 10} {
		candidate := factor * power
		if value <= candidate {
			return candidate
		}
	}
	return 10 * power
}

func formatMetricBytes(value float64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	if value < 0 {
		value = 0
	}
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	precision := 1
	if value >= 100 {
		precision = 0
	}
	return strconv.FormatFloat(value, 'f', precision, 64) + " " + units[unit]
}

func formatMetricGiB(value float64) string {
	return formatMetricBytes(value * 1024 * 1024 * 1024)
}

func (a *UI) metricInsightCard(x, y, w, h int, title string, summary metricinsights.MetricSummary) {
	p := a.palette
	a.panel(x, y, w, h)
	trendColor := p.muted
	if summary.Trend == "RISING" {
		trendColor = p.amber
	} else if summary.Trend == "FALLING" {
		trendColor = p.green
	} else if summary.Trend == "STABLE" {
		trendColor = p.accent
	}
	a.text(x+8, y+2, 82, 16, 9, true, p.fg, title)
	if !summary.Available {
		a.text(x+88, y+2, w-96, 16, 8, false, p.muted, "No valid provider samples")
		return
	}
	a.text(x+88, y+2, w-96, 16, 8, true, trendColor, summary.Trend)
	a.text(x+8, y+18, w-16, 15, 9, false, p.fg, fmt.Sprintf("Now %.1f%%  ·  Avg %.1f%%  ·  Peak %.1f%%", summary.Current, summary.Average, summary.Peak))
	a.text(x+8, y+33, w-16, 14, 8, false, p.muted, fmt.Sprintf("Min %.1f%%  ·  %d valid samples", summary.Minimum, summary.Count))
	detail := summary.ForecastReason
	if summary.TrendAvailable {
		detail = fmt.Sprintf("Slope %+.2f pp/min", summary.SlopePerMinute)
	}
	if summary.ForecastReady {
		detail += fmt.Sprintf("  ·  threshold estimate ~%s", metricForecastDuration(summary.ForecastMinutes))
	} else if summary.TrendAvailable && summary.ForecastReason != "" {
		detail += "  ·  " + summary.ForecastReason
	}
	a.text(x+8, y+47, w-16, h-47, 8, false, p.muted, detail)
}

func metricForecastDuration(minutes float64) string {
	if minutes < 1 {
		return "<1m"
	}
	if minutes < 60 {
		return fmt.Sprintf("%.0fm", minutes)
	}
	hours := minutes / 60
	if hours < 24 {
		return fmt.Sprintf("%.1fh", hours)
	}
	return "24h+"
}

func (a *UI) exportMetricSamples(m core.Machine, samples []metricseries.Sample) {
	if len(samples) == 0 {
		a.notice = "No provider samples are available to export."
		return
	}
	path := filepath.Join(a.dir, "vps-metrics-"+time.Now().Format("20060102-150405")+".csv")
	f, err := os.Create(path)
	if err == nil {
		err = metricinsights.WriteCSV(f, samples)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		a.result(err, "")
		return
	}
	a.result(nil, "Exported provider metrics for "+m.Name+": "+path)
}

func (a *UI) metricSplineChart(x, y, w, h int, title, unit, emptyDetail string, samples []metricseries.Sample, series []metricChartSeries, maxValue float64, yLabel func(float64) string, since time.Duration) {
	p := a.palette
	a.panel(x, y, w, h)
	a.text(x+12, y+7, w-24, 22, 14, true, p.fg, title)
	available := make([]metricChartSeries, 0, len(series))
	for _, line := range series {
		if len(line.Points) > 0 {
			available = append(available, line)
		}
	}
	if len(available) > 1 {
		legendX := x + w - 170
		for _, line := range available {
			a.metricLine(legendX, y+17, legendX+15, y+17, line.Color, 2)
			a.text(legendX+20, y+7, 65, 20, 9, false, p.muted, line.Name)
			legendX += 82
		}
	} else if len(available) == 1 {
		latest := available[0].Points[len(available[0].Points)-1].Y
		label := yLabel(latest)
		a.text(x+w-148, y+7, 136, 22, 10, true, available[0].Color, label)
	}
	plotX, plotY := x+58, y+38
	plotW, plotH := w-74, h-72
	if plotW < 80 || plotH < 60 {
		return
	}
	if len(available) == 0 {
		emptyLabel := "No data in this range."
		if a.metricsBusy {
			emptyLabel = "Waiting for provider samples…"
			emptyDetail = "This panel will update when the provider response arrives."
		}
		a.textCentered(plotX, plotY+plotH/2-24, plotW, 24, 12, false, p.muted, emptyLabel)
		a.textCentered(plotX+8, plotY+plotH/2+2, plotW-16, 34, 9, false, p.muted, emptyDetail)
		a.text(x+12, y+h-25, w-24, 16, 8, false, p.muted, unit)
		return
	}
	if maxValue <= 0 {
		maxValue = niceMetricMax(maxPointValue(available))
	}
	for i := 0; i <= 4; i++ {
		fraction := float64(i) / 4
		gy := plotY + int(math.Round(fraction*float64(plotH)))
		value := maxValue * (1 - fraction)
		a.metricLine(plotX, gy, plotX+plotW, gy, p.edge, 1)
		a.text(x+3, gy-8, 51, 16, 8, false, p.muted, yLabel(value))
	}
	for _, line := range available {
		a.drawMetricSpline(plotX, plotY, plotW, plotH, line.Points, maxValue, line.Color)
	}
	hasTimestamps := len(samples) > 0
	for _, sample := range samples {
		if !sample.HasTimestamp {
			hasTimestamps = false
			break
		}
	}
	if hasTimestamps && since > 0 {
		layout := "15:04"
		if since >= 24*time.Hour {
			layout = "Jan 2 15:04"
		}
		windowStart := time.Now().Add(-since)
		for tick := 0; tick <= 4; tick++ {
			fraction := float64(tick) / 4
			label := windowStart.Add(time.Duration(float64(since) * fraction)).Local().Format(layout)
			labelX := plotX + int(math.Round(fraction*float64(plotW))) - 35
			if tick == 0 {
				labelX = plotX
			} else if tick == 4 {
				labelX = plotX + plotW - 70
			}
			a.textCentered(labelX, y+h-27, 70, 17, 8, false, p.muted, label)
		}
	} else {
		a.text(plotX, y+h-27, 100, 17, 8, false, p.muted, "Oldest sample")
		a.text(plotX+plotW-112, y+h-27, 112, 17, 8, false, p.muted, "Latest sample")
	}
}

func (a *UI) metricLine(x1, y1, x2, y2 int, color uint32, width int) {
	pen := call(g, "CreatePen", 0, max(1, a.px(width)), rgb(color))
	old := call(g, "SelectObject", a.dc, pen)
	var previous point
	call(g, "MoveToEx", a.dc, a.px(x1), a.px(y1), P(unsafe.Pointer(&previous)))
	call(g, "LineTo", a.dc, a.px(x2), a.px(y2))
	call(g, "SelectObject", a.dc, old)
	call(g, "DeleteObject", pen)
}

func (a *UI) drawMetricSpline(plotX, plotY, plotW, plotH int, values []metricChartPoint, maxValue float64, color uint32) {
	if len(values) == 0 || maxValue <= 0 {
		return
	}
	points := make([]point, 0, len(values))
	for _, value := range values {
		x := plotX + int(math.Round(value.X*float64(plotW)))
		y := plotY + plotH - int(math.Round(value.Y/maxValue*float64(plotH)))
		if y < plotY {
			y = plotY
		}
		if y > plotY+plotH {
			y = plotY + plotH
		}
		points = append(points, point{X: int32(a.px(x)), Y: int32(a.px(y))})
	}
	if len(points) == 1 {
		a.metricDot(points[0], color)
		return
	}
	bezier := make([]point, 0, 1+3*(len(points)-1))
	bezier = append(bezier, points[0])
	for i := 0; i < len(points)-1; i++ {
		p0 := points[max(0, i-1)]
		p1 := points[i]
		p2 := points[i+1]
		p3 := points[min(len(points)-1, i+2)]
		c1 := point{X: p1.X + (p2.X-p0.X)/6, Y: p1.Y + (p2.Y-p0.Y)/6}
		c2 := point{X: p2.X - (p3.X-p1.X)/6, Y: p2.Y - (p3.Y-p1.Y)/6}
		bezier = append(bezier, c1, c2, p2)
	}
	pen := call(g, "CreatePen", 0, max(1, a.px(2)), rgb(color))
	old := call(g, "SelectObject", a.dc, pen)
	call(g, "PolyBezier", a.dc, P(unsafe.Pointer(&bezier[0])), uintptr(len(bezier)))
	call(g, "SelectObject", a.dc, old)
	call(g, "DeleteObject", pen)
	runtime.KeepAlive(bezier)
	if len(points) <= 80 {
		for _, pt := range points {
			a.metricDot(pt, color)
		}
	}
}

func (a *UI) metricDot(center point, color uint32) {
	radius := max(2, a.px(3))
	brush := call(g, "CreateSolidBrush", rgb(color))
	pen := call(g, "CreatePen", 0, 1, rgb(color))
	oldBrush := call(g, "SelectObject", a.dc, brush)
	oldPen := call(g, "SelectObject", a.dc, pen)
	call(g, "Ellipse", a.dc, int(center.X)-radius, int(center.Y)-radius, int(center.X)+radius+1, int(center.Y)+radius+1)
	call(g, "SelectObject", a.dc, oldBrush)
	call(g, "SelectObject", a.dc, oldPen)
	call(g, "DeleteObject", brush)
	call(g, "DeleteObject", pen)
}

func shortCountdown(remaining time.Duration) string {
	if remaining <= 0 {
		return "now"
	}
	seconds := int(math.Ceil(remaining.Seconds()))
	return fmt.Sprintf("%ds", seconds)
}

// evaluateResourceAlerts is called from the visible Metrics page only. The
// monitor tick already enforces foreground-window and RUNNING-VPS gating.
func (a *UI) evaluateResourceAlerts(m core.Machine, samples []metricseries.Sample, settings core.IntelligenceSettings) []intelligence.ResourceAlert {
	visibleForeground := a.hwnd != 0 && call(u, "IsWindowVisible", a.hwnd) != 0 && call(u, "IsIconic", a.hwnd) == 0 && call(u, "GetForegroundWindow") == a.hwnd
	if !a.metricsPollingActive || a.page != "VPS metrics" || !visibleForeground || m.State != "RUNNING" || !settings.ResourceAlertsEnabled || a.metricsLastUpdated.IsZero() || time.Since(a.metricsLastUpdated) > 2*metricsPollInterval {
		if !settings.ResourceAlertsEnabled && a.resourceAlertActive != nil {
			delete(a.resourceAlertActive, m.ID+":CPU")
			delete(a.resourceAlertActive, m.ID+":Memory")
		}
		return nil
	}
	if a.resourceAlertActive == nil {
		a.resourceAlertActive = map[string]bool{}
	}
	levels := intelligence.ResourceLevels(samples)
	for resource, level := range levels {
		threshold := settings.CPUWarningPct
		if resource == "Memory" {
			threshold = settings.MemoryWarningPct
		}
		if level < float64(threshold) {
			delete(a.resourceAlertActive, m.ID+":"+resource)
		}
	}
	alerts := intelligence.EvaluateResourceAlerts(samples, settings)
	for _, alert := range alerts {
		key := m.ID + ":" + alert.Resource
		if a.resourceAlertActive[key] {
			continue
		}
		message := fmt.Sprintf("%s is %.1f%%, above the configured %.0f%% threshold for two consecutive provider samples.", alert.Resource, alert.CurrentPct, alert.ThresholdPct)
		a.notifyEvent("resource_high", "VPS resource usage high · "+m.Name, message)
		a.resourceAlertActive[key] = true
	}
	return alerts
}
