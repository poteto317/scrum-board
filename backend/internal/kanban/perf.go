package kanban

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxPerfLabel       = 200
	maxPerfNote        = 500
	maxPerfSource      = 100
	maxPerfPath        = 500
	maxPerfMethod      = 16
	maxPerfSamples     = 100
	perfListLimit      = 200
	maxPerfMs          = 600_000
	maxPerfBytes int64 = 1<<31 - 1
)

// PerfSample is one endpoint (or named path) measurement inside a run.
type PerfSample struct {
	Path      string `json:"path"`
	Method    string `json:"method,omitempty"`
	MedianMs  int64  `json:"medianMs"`
	P95Ms     *int64 `json:"p95Ms,omitempty"`
	TTFBMs    *int64 `json:"ttfbMs,omitempty"`
	Bytes     *int64 `json:"bytes,omitempty"`
	GzipBytes *int64 `json:"gzipBytes,omitempty"`
}

// PerfRecord is one performance measurement run for a project.
type PerfRecord struct {
	ID              int64        `json:"id"`
	ProjectID       int64        `json:"projectId"`
	Label           string       `json:"label"`
	Note            *string      `json:"note"`
	Source          *string      `json:"source"`
	Samples         []PerfSample `json:"samples"`
	SampleCount     int          `json:"sampleCount"`
	MedianMsAvg     int64        `json:"medianMsAvg"`
	CreatedByUserID int64        `json:"createdByUserId"`
	CreatedByName   string       `json:"createdByName"`
	CreatedAt       time.Time    `json:"createdAt"`
}

// perfMedianMsAvg is Math.round of the mean of sample medianMs (0 if empty).
func perfMedianMsAvg(samples []PerfSample) int64 {
	if len(samples) == 0 {
		return 0
	}
	var sum int64
	for _, s := range samples {
		sum += s.MedianMs
	}
	n := int64(len(samples))
	return (sum + n/2) / n
}

func applyPerfSampleSummary(rec *PerfRecord) {
	if rec.Samples == nil {
		rec.Samples = []PerfSample{}
	}
	rec.SampleCount = len(rec.Samples)
	rec.MedianMsAvg = perfMedianMsAvg(rec.Samples)
}

// PerfRecordInput is the create body.
type PerfRecordInput struct {
	Label   string            `json:"label"`
	Note    *string           `json:"note"`
	Source  *string           `json:"source"`
	Samples []PerfSampleInput `json:"samples"`
}

// PerfSampleInput allows omitted optional numbers (nil) vs explicit 0.
type PerfSampleInput struct {
	Path      string `json:"path"`
	Method    string `json:"method"`
	MedianMs  *int64 `json:"medianMs"`
	P95Ms     *int64 `json:"p95Ms"`
	TTFBMs    *int64 `json:"ttfbMs"`
	Bytes     *int64 `json:"bytes"`
	GzipBytes *int64 `json:"gzipBytes"`
}

// PreparedPerfInput is validated create data for persistence.
type PreparedPerfInput struct {
	Label   string
	Note    *string
	Source  *string
	Samples []PerfSample
}

func preparePerfRecordInput(in PerfRecordInput) (out PreparedPerfInput, problem string) {
	label := strings.TrimSpace(in.Label)
	if label == "" || utf8.RuneCountInString(label) > maxPerfLabel {
		return out, "ラベルは1〜200文字で入力してください。"
	}
	note, ok := normalizePerfOptionalText(in.Note, maxPerfNote)
	if !ok {
		return out, "メモは500文字以内で入力してください。"
	}
	source, ok := normalizePerfOptionalText(in.Source, maxPerfSource)
	if !ok {
		return out, "source は100文字以内で入力してください。"
	}
	if len(in.Samples) < 1 || len(in.Samples) > maxPerfSamples {
		return out, "samples は1〜100件で指定してください。"
	}
	samples := make([]PerfSample, 0, len(in.Samples))
	for _, raw := range in.Samples {
		sample, sampleProblem := preparePerfSample(raw)
		if sampleProblem != "" {
			return out, sampleProblem
		}
		samples = append(samples, sample)
	}
	return PreparedPerfInput{Label: label, Note: note, Source: source, Samples: samples}, ""
}

func preparePerfSample(in PerfSampleInput) (PerfSample, string) {
	path := strings.TrimSpace(in.Path)
	if path == "" || utf8.RuneCountInString(path) > maxPerfPath {
		return PerfSample{}, "path は1〜500文字で入力してください。"
	}
	if in.MedianMs == nil || !validPerfMs(*in.MedianMs) {
		return PerfSample{}, "medianMs は0〜600000の整数で指定してください。"
	}
	method := strings.TrimSpace(in.Method)
	if utf8.RuneCountInString(method) > maxPerfMethod {
		return PerfSample{}, "method は16文字以内で入力してください。"
	}
	out := PerfSample{Path: path, MedianMs: *in.MedianMs}
	if method != "" {
		out.Method = method
	}
	if in.P95Ms != nil {
		if !validPerfMs(*in.P95Ms) {
			return PerfSample{}, "p95Ms は0〜600000の整数で指定してください。"
		}
		v := *in.P95Ms
		out.P95Ms = &v
	}
	if in.TTFBMs != nil {
		if !validPerfMs(*in.TTFBMs) {
			return PerfSample{}, "ttfbMs は0〜600000の整数で指定してください。"
		}
		v := *in.TTFBMs
		out.TTFBMs = &v
	}
	if in.Bytes != nil {
		if !validPerfBytes(*in.Bytes) {
			return PerfSample{}, "bytes は0〜2147483647の整数で指定してください。"
		}
		v := *in.Bytes
		out.Bytes = &v
	}
	if in.GzipBytes != nil {
		if !validPerfBytes(*in.GzipBytes) {
			return PerfSample{}, "gzipBytes は0〜2147483647の整数で指定してください。"
		}
		v := *in.GzipBytes
		out.GzipBytes = &v
	}
	return out, ""
}

func normalizePerfOptionalText(raw *string, max int) (*string, bool) {
	if raw == nil {
		return nil, true
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, true
	}
	if utf8.RuneCountInString(trimmed) > max {
		return nil, false
	}
	return &trimmed, true
}

func validPerfMs(v int64) bool {
	return v >= 0 && v <= maxPerfMs
}

func validPerfBytes(v int64) bool {
	return v >= 0 && v <= maxPerfBytes
}
