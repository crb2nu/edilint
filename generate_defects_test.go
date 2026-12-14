package edilint

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestGenerateCleanBytesUnchanged(t *testing.T) {
	// Digests captured before adding new formats or defect support; hl7v2
	// recaptured when FHS and BHS control IDs moved to FHS-11 and BHS-11.
	for kind, want := range map[string]string{
		"837p":  "974140c263948d772e60d0bc34aea1d14cecfb3a73dff4cf37a2937c27fe5621",
		"835":   "732199648207db3ba48e0f8a56fa5384ab0ab6e026b1b18cac81defc59580783",
		"hl7v2": "7c84213b2c015909547833299d25b43a6129047e7f98337a3db88b4f61a83058",
	} {
		var b bytes.Buffer
		if err := Generate(&b, GenerateOptions{Kind: kind}); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(b.Bytes())); got != want {
			t.Errorf("%s clean bytes changed: digest %s, want %s", kind, got, want)
		}
	}
}

func TestGenerateDefectCombinations(t *testing.T) {
	for kind, ids := range map[string][]string{
		"837p":    {"EL3005", "EL3006", "EL3007", "EL3008"},
		"835":     {"EL3005", "EL3006", "EL3007", "EL3008"},
		"hl7v2":   {"EL6003", "EL6004", "EL6007"},
		"edifact": {"EL7003", "EL7005", "EL7006", "EL7010"},
	} {
		for _, count := range []int{1, 10} {
			for mask := 0; mask < 1<<len(ids); mask++ {
				t.Run(fmt.Sprintf("%s/%d/%d", kind, count, mask), func(t *testing.T) {
					opts := GenerateOptions{Kind: kind, Count: count, ControlNumber: 999999999, Date: "2024-02-29"}
					var defects []string
					for i, id := range ids {
						if mask&(1<<i) != 0 {
							defects = append(defects, id)
						}
					}
					// Duplicate-control defects need a second message.
					if slices.Contains(defects, "EL6007") || slices.Contains(defects, "EL7010") {
						opts.Count = max(count, 2)
					}
					var clean, defective, reversed bytes.Buffer
					if err := Generate(&clean, opts); err != nil {
						t.Fatal(err)
					}
					opts.Defects = defects
					if err := Generate(&defective, opts); err != nil {
						t.Fatal(err)
					}
					requireGeneratedFindings(t, Lint("defects", defective.Bytes(), Options{}), opts.Defects)
					rep, err := LintReader("defects", bytes.NewReader(defective.Bytes()), Options{})
					if err != nil {
						t.Fatal(err)
					}
					requireGeneratedFindings(t, rep, opts.Defects)

					fixed, repairs := Fix(defective.Bytes(), FixOptions{})
					var remaining []string
					for _, id := range []string{"EL3005", "EL6007", "EL7006", "EL7010"} {
						if slices.Contains(opts.Defects, id) {
							remaining = append(remaining, id)
						}
					}
					if len(remaining) == 0 && !bytes.Equal(fixed, clean.Bytes()) {
						t.Fatal("fix did not restore the original clean fixture")
					}
					requireGeneratedFindings(t, Lint("fixed", fixed, Options{}), remaining)
					if len(repairs) != len(opts.Defects)-len(remaining) {
						t.Fatalf("unexpected repairs: %+v", repairs)
					}

					slices.Reverse(opts.Defects)
					if err := Generate(&reversed, opts); err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(defective.Bytes(), reversed.Bytes()) {
						t.Fatal("selection order changed fixture bytes")
					}
				})
			}
		}
	}
}

func requireGeneratedFindings(t *testing.T, rep *Report, want []string) {
	t.Helper()
	var got []string
	for _, f := range rep.Findings {
		got = append(got, f.ID)
		severity := SeverityError
		if f.ID == "EL6007" {
			severity = SeverityWarning
		}
		if f.Severity != severity {
			t.Errorf("%s severity = %s, want %s", f.ID, f.Severity, severity)
		}
	}
	want = slices.Clone(want)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("findings=%v, want exactly %v: %+v", got, want, rep.Findings)
	}
}

func TestGenerateDefectValidation(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		defects []string
		want    string
	}{
		{"837p", []string{""}, "unsupported"},
		{"837p", []string{"EL9999"}, "unsupported"},
		{"837p", []string{"EL1001"}, "unsupported"},
		{"837p", []string{"EL3006", "EL6003"}, "only supported for hl7v2"},
		{"hl7v2", []string{"EL6003", "EL3006"}, "only supported for 837p"},
		{"835", []string{"EL3006", "EL6003"}, "only supported for hl7v2"},
		{"edifact", []string{"EL7004"}, "unsupported"},
		{"edifact", []string{"EL7003", "EL3006"}, "only supported for 837p"},
		{"edifact", []string{"EL6003"}, "only supported for hl7v2"},
		{"837p", []string{"EL7003"}, "only supported for edifact"},
		{"hl7v2", []string{"EL7005"}, "only supported for edifact"},
		{"edifact", []string{"EL7006", " el7006 "}, "duplicate"},
		{"837p", []string{"EL3006", " el3006 "}, "duplicate"},
		{"hl7v2", []string{"EL6004", "EL6004"}, "duplicate"},
		{"837p", []string{"EL3006,EL3007"}, "unsupported"},
		{"edifact", []string{"EL6007"}, "only supported for hl7v2"},
		{"837p", []string{"EL6007"}, "only supported for hl7v2"},
		{"hl7v2", []string{"EL7010"}, "only supported for edifact"},
		{"hl7v2", []string{"EL6007", " el6007 "}, "duplicate"},
		{"edifact", []string{"EL7010", "el7010"}, "duplicate"},
		{"hl7v2", []string{"EL6007"}, "defect EL6007 needs at least 2 messages"},
		{"edifact", []string{"EL7006", "EL7010"}, "defect EL7010 needs at least 2 messages"},
	} {
		var b bytes.Buffer
		err := Generate(&b, GenerateOptions{Kind: tc.kind, Count: 1, Defects: tc.defects})
		if err == nil || !strings.Contains(err.Error(), tc.want) || b.Len() != 0 {
			t.Errorf("%+v: error=%v, wrote %d bytes", tc, err, b.Len())
		}
	}
	var b bytes.Buffer
	if err := Generate(&b, GenerateOptions{Kind: "837p", Defects: []string{" el3006 "}}); err != nil {
		t.Fatal(err)
	}
	requireGeneratedFindings(t, Lint("normalized", b.Bytes(), Options{}), []string{"EL3006"})
}

func TestGenerateDuplicateControlDefects(t *testing.T) {
	for _, tc := range []struct{ kind, id, record string }{
		{"hl7v2", "EL6007", "MSH"},
		{"edifact", "EL7010", "UNH"},
	} {
		kind, id := tc.kind, tc.id
		var b bytes.Buffer
		if err := Generate(&b, GenerateOptions{Kind: kind, Count: 3, Defects: []string{id}}); err != nil {
			t.Fatal(err)
		}
		rep := Lint("dup", b.Bytes(), Options{})
		requireGeneratedFindings(t, rep, []string{id})
		streamed, err := LintReader("dup", bytes.NewReader(b.Bytes()), Options{})
		if err != nil {
			t.Fatal(err)
		}
		requireGeneratedFindings(t, streamed, []string{id})
		got, want := streamed.Findings[0], rep.Findings[0]
		if got.Record != tc.record || got.Line != want.Line || got.RecordNumber != want.RecordNumber {
			t.Errorf("%s: Lint %+v and LintReader %+v disagree", id, rep.Findings[0], streamed.Findings[0])
		}
	}
}
