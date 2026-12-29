// Package metricseries parses provider-reported InstaBox host samples.
// It deliberately leaves absent metrics absent: it never derives network or
// disk-I/O activity from capacity, billing totals, or other unrelated fields.
package metricseries

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Sample struct {
	Timestamp           time.Time
	HasTimestamp        bool
	CPUUsedPct          *float64
	CPUCount            *float64
	MemUsedBytes        *float64
	MemTotalBytes       *float64
	DiskTotalBytes      *float64
	NetworkEgressBytes  *float64
	NetworkIngressBytes *float64
	DiskReadBytes       *float64
	DiskWriteBytes      *float64
}

func (s Sample) HasValues() bool {
	return s.CPUUsedPct != nil || s.MemUsedBytes != nil ||
		s.NetworkEgressBytes != nil || s.NetworkIngressBytes != nil ||
		s.DiskReadBytes != nil || s.DiskWriteBytes != nil
}

// Parse accepts the documented array-of-samples response and common response
// wrappers (samples/data/metrics/items). Unknown fields are ignored. The
// provider's sample order is retained unless every sample has a timestamp.
func Parse(raw []byte) ([]Sample, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("parse provider metrics: %w", err)
	}

	rows := findSampleRows(root, 0)
	if len(rows) == 0 && looksLikeSample(root) {
		rows = []any{root}
	}
	out := make([]Sample, 0, len(rows))
	allTimed := len(rows) > 0
	for _, row := range rows {
		obj, ok := row.(map[string]any)
		if !ok {
			continue
		}
		s := parseSample(obj)
		if !s.HasValues() {
			continue
		}
		if !s.HasTimestamp {
			allTimed = false
		}
		out = append(out, s)
	}
	if allTimed && len(out) > 1 {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Timestamp.Before(out[j].Timestamp) })
	}
	return out, nil
}

func findSampleRows(v any, depth int) []any {
	if depth > 7 {
		return nil
	}
	switch value := v.(type) {
	case []any:
		for _, item := range value {
			if _, ok := item.(map[string]any); ok {
				return value
			}
		}
	case map[string]any:
		// Prefer explicit sample containers before searching arbitrary nested
		// objects, so an envelope's metadata cannot be mistaken for a sample.
		for _, key := range []string{"samples", "points", "items", "data", "metrics", "result"} {
			if child, ok := value[key]; ok {
				if rows := findSampleRows(child, depth+1); len(rows) > 0 {
					return rows
				}
			}
		}
		for _, child := range value {
			if rows := findSampleRows(child, depth+1); len(rows) > 0 {
				return rows
			}
		}
	}
	return nil
}

func looksLikeSample(v any) bool {
	obj, ok := v.(map[string]any)
	if !ok {
		return false
	}
	numbers := map[string]float64{}
	times := map[string]any{}
	walk(obj, "", numbers, times, 0)
	return len(numbers) > 0
}

func parseSample(obj map[string]any) Sample {
	numbers := map[string]float64{}
	times := map[string]any{}
	walk(obj, "", numbers, times, 0)
	s := Sample{}
	s.CPUUsedPct = firstNumber(numbers, "cpuusedpct", "cpupercent", "cpuusagepct", "cpuusagepercent", "cpuusedpercent")
	s.CPUCount = firstNumber(numbers, "cpucount", "vcpus", "virtualcpus")
	s.MemUsedBytes = firstNumber(numbers, "memused", "memusedbytes", "memoryused", "memoryusedbytes", "memorybytes")
	s.MemTotalBytes = firstNumber(numbers, "memtotal", "memtotalbytes", "memorytotal", "memorytotalbytes")
	s.DiskTotalBytes = firstNumber(numbers, "disktotal", "disktotalbytes", "diskcapacitybytes")
	s.NetworkEgressBytes = firstNumber(numbers, "networkegressbytes", "egressbytes", "networkoutbytes", "networktxbytes", "txbytes", "sentbytes")
	s.NetworkIngressBytes = firstNumber(numbers, "networkingressbytes", "ingressbytes", "networkinbytes", "networkrxbytes", "rxbytes", "receivedbytes")
	s.DiskReadBytes = firstNumber(numbers, "diskreadbytes", "readbytes", "diskreadbytespersecond", "readbytespersecond", "diskreadbps")
	s.DiskWriteBytes = firstNumber(numbers, "diskwritebytes", "writebytes", "diskwritebytespersecond", "writebytespersecond", "diskwritebps")
	if raw, ok := firstTime(times, "timestamp", "sampledAt", "recordedAt", "time", "at", "createdAt"); ok {
		if parsed, valid := parseTimestamp(raw); valid {
			s.Timestamp = parsed
			s.HasTimestamp = true
		}
	}
	return s
}

func walk(v any, path string, numbers map[string]float64, times map[string]any, depth int) {
	if depth > 6 {
		return
	}
	switch value := v.(type) {
	case map[string]any:
		for key, child := range value {
			full := key
			if path != "" {
				full = path + "." + key
			}
			normalized := normalize(full)
			if isTimeKey(normalize(key)) {
				times[normalized] = child
			}
			if number, ok := asFloat(child); ok {
				numbers[normalized] = number
			}
			walk(child, full, numbers, times, depth+1)
		}
	}
}

func normalize(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func firstNumber(values map[string]float64, aliases ...string) *float64 {
	for _, alias := range aliases {
		if value, ok := values[alias]; ok {
			v := value
			return &v
		}
	}
	// Support the same fields nested below response envelopes, e.g.
	// metrics.cpuUsedPct or memory.used.
	for _, alias := range aliases {
		for path, value := range values {
			if strings.HasSuffix(path, alias) {
				v := value
				return &v
			}
		}
	}
	return nil
}

func isTimeKey(key string) bool {
	switch key {
	case "timestamp", "sampledat", "recordedat", "time", "at", "createdat":
		return true
	default:
		return false
	}
}

func firstTime(values map[string]any, aliases ...string) (any, bool) {
	for _, alias := range aliases {
		if value, ok := values[normalize(alias)]; ok {
			return value, true
		}
	}
	for _, alias := range aliases {
		n := normalize(alias)
		for path, value := range values {
			if strings.HasSuffix(path, n) {
				return value, true
			}
		}
	}
	return nil, false
}

func asFloat(v any) (float64, bool) {
	switch value := v.(type) {
	case json.Number:
		n, err := value.Float64()
		return n, err == nil
	case float64:
		return value, true
	case float32:
		return float64(value), true
	case int:
		return float64(value), true
	case int64:
		return float64(value), true
	case uint64:
		return float64(value), true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func parseTimestamp(v any) (time.Time, bool) {
	if text, ok := v.(string); ok {
		text = strings.TrimSpace(text)
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05Z07:00"} {
			if parsed, err := time.Parse(layout, text); err == nil {
				return parsed.UTC(), true
			}
		}
	}
	if n, ok := asFloat(v); ok && n > 0 {
		// JSON timestamps may be Unix seconds or milliseconds.
		if n >= 1e12 {
			return time.UnixMilli(int64(n)).UTC(), true
		}
		return time.Unix(int64(n), int64((n-float64(int64(n)))*float64(time.Second))).UTC(), true
	}
	return time.Time{}, false
}
