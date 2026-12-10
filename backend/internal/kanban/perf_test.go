package kanban

import "testing"

func i64(v int64) *int64 { return &v }

func TestPreparePerfRecordInputOK(t *testing.T) {
	note := "  hello  "
	in := PerfRecordInput{
		Label:  "  run-1  ",
		Note:   &note,
		Source: ptrStr("  curl-bench  "),
		Samples: []PerfSampleInput{
			{Path: " /api/board ", MedianMs: i64(100), Method: " GET ", P95Ms: i64(0), Bytes: i64(10)},
		},
	}
	out, problem := preparePerfRecordInput(in)
	if problem != "" {
		t.Fatalf("unexpected problem: %s", problem)
	}
	if out.Label != "run-1" || out.Note == nil || *out.Note != "hello" || out.Source == nil || *out.Source != "curl-bench" {
		t.Fatalf("normalize failed: %+v", out)
	}
	if out.Samples[0].Path != "/api/board" || out.Samples[0].Method != "GET" {
		t.Fatalf("sample normalize: %+v", out.Samples[0])
	}
	if out.Samples[0].P95Ms == nil || *out.Samples[0].P95Ms != 0 {
		t.Fatalf("want p95Ms=0 distinct from omit")
	}
}

func TestPreparePerfRecordInputRejects(t *testing.T) {
	tooManySamples := make([]PerfSampleInput, maxPerfSamples+1)
	for i := range tooManySamples {
		tooManySamples[i] = PerfSampleInput{Path: "/x", MedianMs: i64(1)}
	}
	cases := []struct {
		name string
		in   PerfRecordInput
	}{
		{"blank label", PerfRecordInput{Label: "   ", Samples: []PerfSampleInput{{Path: "/x", MedianMs: i64(1)}}}},
		{"empty samples", PerfRecordInput{Label: "a", Samples: nil}},
		{"too many samples", PerfRecordInput{Label: "a", Samples: tooManySamples}},
		{"blank path", PerfRecordInput{Label: "a", Samples: []PerfSampleInput{{Path: "  ", MedianMs: i64(1)}}}},
		{"missing median", PerfRecordInput{Label: "a", Samples: []PerfSampleInput{{Path: "/x"}}}},
		{"median too large", PerfRecordInput{Label: "a", Samples: []PerfSampleInput{{Path: "/x", MedianMs: i64(maxPerfMs + 1)}}}},
		{"method too long", PerfRecordInput{Label: "a", Samples: []PerfSampleInput{{Path: "/x", MedianMs: i64(1), Method: "ABCDEFGHIJKLMNOPQ"}}}},
		{"bytes negative", PerfRecordInput{Label: "a", Samples: []PerfSampleInput{{Path: "/x", MedianMs: i64(1), Bytes: i64(-1)}}}},
		{"bytes too large", PerfRecordInput{Label: "a", Samples: []PerfSampleInput{{Path: "/x", MedianMs: i64(1), Bytes: i64(maxPerfBytes + 1)}}}},
		{"gzipBytes negative", PerfRecordInput{Label: "a", Samples: []PerfSampleInput{{Path: "/x", MedianMs: i64(1), GzipBytes: i64(-1)}}}},
		{"gzipBytes too large", PerfRecordInput{Label: "a", Samples: []PerfSampleInput{{Path: "/x", MedianMs: i64(1), GzipBytes: i64(maxPerfBytes + 1)}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, problem := preparePerfRecordInput(tc.in); problem == "" {
				t.Fatal("expected problem")
			}
		})
	}
}

func TestPreparePerfRecordInputEmptyNoteNull(t *testing.T) {
	empty := "  "
	out, problem := preparePerfRecordInput(PerfRecordInput{
		Label: "a", Note: &empty, Samples: []PerfSampleInput{{Path: "/x", MedianMs: i64(1)}},
	})
	if problem != "" {
		t.Fatal(problem)
	}
	if out.Note != nil {
		t.Fatalf("want nil note, got %q", *out.Note)
	}
}

func ptrStr(s string) *string { return &s }
