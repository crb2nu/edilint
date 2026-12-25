package edilint

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestEdifactCleanFixtureIsClean(t *testing.T) {
	rep := lintFixture(t, "edifact_clean.edi", Options{})
	if rep.Format != FormatEdifact {
		t.Fatalf("format = %s, want %s", rep.Format, FormatEdifact)
	}
	requireClean(t, rep)
}

func TestEdifactBrokenFixture(t *testing.T) {
	// The fixture plants: a UNT-1 that over-declares, a UNT-2 that does not
	// match its UNH-1, a UNZ whose reference and count are both wrong, and a
	// segment after UNZ.
	rep := lintFixture(t, "edifact_broken.edi", Options{})

	wants := map[string]int{
		RuleEdifactSegmentCount:     1,
		RuleEdifactControlRef:       2,
		RuleEdifactInterchangeCount: 1,
		RuleEdifactTrailing:         1,
	}
	for rule, want := range wants {
		if n := countRule(rep, rule); n != want {
			t.Errorf("%s occurs %d time(s), want %d: %v", rule, n, want, ruleNames(rep))
		}
	}
	if rep.Summary.Total != 5 {
		t.Errorf("total = %d, want the 5 planted defects: %v", rep.Summary.Total, ruleNames(rep))
	}
}

func TestEdifactPairing(t *testing.T) {
	tests := []struct {
		name string
		body string
		rule string
	}{
		{"UNB never closed", "UNB+UNOA:4+A+B+260115:1430+R1'", RuleEdifactUnclosed},
		{"UNH never closed", "UNB+UNOA:4+A+B+260115:1430+R1'UNH+M1+ORDERS:D:96A:UN'UNZ+1+R1'",
			RuleEdifactUnclosed},
		{"UNT without UNH", "UNB+UNOA:4+A+B+260115:1430+R1'UNT+2+M1'UNZ+0+R1'", RuleEdifactUnopened},
		{"UNZ without UNB", "UNB+UNOA:4+A+B+260115:1430+R1'UNZ+0+R1'UNZ+0+R1'", RuleEdifactUnopened},
		{"UNH outside an interchange", "UNB+UNOA:4+A+B+260115:1430+R1'UNZ+0+R1'UNH+M1+ORDERS:D:96A:UN'",
			RuleEdifactNesting},
		{"UNE without UNG", "UNB+UNOA:4+A+B+260115:1430+R1'UNE+1+G1'UNZ+0+R1'", RuleEdifactUnopened},
		{"empty UNB-5", "UNB+UNOA:4+A+B+260115:1430'UNZ+0+'", RuleEdifactControlRef},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Lint("pair.edi", []byte(tc.body), Options{})
			if rep.Format != FormatEdifact {
				t.Fatalf("format = %s, want %s", rep.Format, FormatEdifact)
			}
			if firstOf(rep, tc.rule) == nil {
				t.Errorf("expected %s, got %v", tc.rule, ruleNames(rep))
			}
		})
	}
}

func TestEdifactEmptyGroupAndMessageReference(t *testing.T) {
	type at struct {
		record string
		line   int
	}
	tests := []struct {
		name string
		body string
		want []at
	}{
		{"empty UNG-5 and UNE-2",
			"UNB+UNOA:4+A+B+260115:1430+R1'\nUNG+ORDERS+A+B+260115:1430++UN+D:96A'\n" +
				"UNH+M1+ORDERS:D:96A:UN'\nUNT+2+M1'\nUNE+1+'\nUNZ+1+R1'\n",
			[]at{{"UNG", 2}}},
		{"empty UNH-1 and UNT-2",
			"UNB+UNOA:4+A+B+260115:1430+R1'\nUNH++ORDERS:D:96A:UN'\nUNT+2+'\nUNZ+1+R1'\n",
			[]at{{"UNH", 2}}},
		{"whitespace-only UNG-5 and UNE-2",
			"UNB+UNOA:4+A+B+260115:1430+R1'\nUNG+ORDERS+A+B+260115:1430+  +UN+D:96A'\n" +
				"UNH+M1+ORDERS:D:96A:UN'\nUNT+2+M1'\nUNE+1+  '\nUNZ+1+R1'\n",
			[]at{{"UNG", 2}}},
		{"whitespace-only UNH-1 and UNT-2",
			"UNB+UNOA:4+A+B+260115:1430+R1'\nUNH+ +ORDERS:D:96A:UN'\nUNT+2+ '\nUNZ+1+R1'\n",
			[]at{{"UNH", 2}}},
		{"empty UNH-1 with non-empty UNT-2",
			"UNB+UNOA:4+A+B+260115:1430+R1'\nUNH++ORDERS:D:96A:UN'\nUNT+2+M1'\nUNZ+1+R1'\n",
			[]at{{"UNH", 2}, {"UNT", 3}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			mem := Lint("stream", data, Options{})
			streamed, err := LintReader("stream", bytes.NewReader(data), Options{})
			if err != nil {
				t.Fatalf("LintReader: %v", err)
			}
			for api, rep := range map[string]*Report{"Lint": mem, "LintReader": streamed} {
				if rep.Format != FormatEdifact {
					t.Fatalf("%s: format = %s, want %s", api, rep.Format, FormatEdifact)
				}
				if rep.Summary.Total != len(tc.want) {
					t.Errorf("%s: total = %d, want %d: %v", api, rep.Summary.Total, len(tc.want), ruleNames(rep))
				}
				var got []at
				for _, f := range rep.Findings {
					if f.Rule != RuleEdifactControlRef || f.Severity != SeverityError {
						continue
					}
					got = append(got, at{f.Record, f.Line})
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s: %s errors at %v, want %v", api, RuleEdifactControlRef, got, tc.want)
				}
			}
			compareStreamReport(t, data, Options{}, streamed)
		})
	}
}

func TestEdifactMixedGroupsAndMessages(t *testing.T) {
	type at struct {
		record string
		line   int
	}
	const (
		unb   = "UNB+UNOA:4+A+B+260115:1430+R1'\n"
		group = "UNG+ORDERS+A+B+260115:1430+G1+UN+D:96A'\nUNH+M1+ORDERS:D:96A:UN'\nUNT+2+M1'\nUNE+1+G1'\n"
		bare  = "UNH+M2+ORDERS:D:96A:UN'\nUNT+2+M2'\n"
		unz   = "UNZ+1+R1'\n"
	)
	tests := []struct {
		name string
		body string
		want []at
	}{
		{"group then bare message", unb + group + bare + unz, []at{{"UNH", 6}}},
		{"bare message then group", unb + bare + group + unz, []at{{"UNG", 4}}},
		{"two mixed interchanges",
			unb + group + bare + bare + unz + unb + bare + group + group + unz,
			[]at{{"UNH", 6}, {"UNG", 14}}},
		{"grouped only", unb + group + group + "UNZ+2+R1'\n", nil},
		{"ungrouped only", unb + bare + bare + "UNZ+2+R1'\n", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			mem := Lint("stream", data, Options{})
			streamed, err := LintReader("stream", bytes.NewReader(data), Options{})
			if err != nil {
				t.Fatalf("LintReader: %v", err)
			}
			for api, rep := range map[string]*Report{"Lint": mem, "LintReader": streamed} {
				if rep.Format != FormatEdifact {
					t.Fatalf("%s: format = %s, want %s", api, rep.Format, FormatEdifact)
				}
				var got []at
				for _, f := range rep.Findings {
					if f.Rule != RuleEdifactNesting {
						continue
					}
					if f.Severity != SeverityError || !strings.Contains(f.Message, "not both") {
						t.Errorf("%s: unexpected finding %+v", api, f)
					}
					got = append(got, at{f.Record, f.Line})
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s: %s errors at %v, want %v", api, RuleEdifactNesting, got, tc.want)
				}
			}
			compareStreamReport(t, data, Options{}, streamed)
		})
	}
}

func TestEdifactFunctionalGroups(t *testing.T) {
	clean := "UNB+UNOA:4+A+B+260115:1430+R1'" +
		"UNG+ORDERS+A+B+260115:1430+G1+UN+D:96A'" +
		"UNH+M1+ORDERS:D:96A:UN'UNT+2+M1'" +
		"UNE+1+G1'UNZ+1+R1'"
	rep := Lint("group.edi", []byte(clean), Options{})
	requireClean(t, rep)

	// With groups in use, UNZ-1 counts groups, not messages; the group trailer
	// recounts its messages and matches its reference.
	broken := strings.NewReplacer("UNE+1+G1", "UNE+2+G9").Replace(clean)
	rep = Lint("group.edi", []byte(broken), Options{})
	if firstOf(rep, RuleEdifactGroupCount) == nil {
		t.Errorf("expected %s, got %v", RuleEdifactGroupCount, ruleNames(rep))
	}
	if firstOf(rep, RuleEdifactControlRef) == nil {
		t.Errorf("expected %s for UNG-5/UNE-2, got %v", RuleEdifactControlRef, ruleNames(rep))
	}
}

func TestEdifactUNADeclaredSeparators(t *testing.T) {
	// A UNA that moves the segment terminator to "~" governs the whole file.
	body := "UNA:+.? ~UNB+UNOA:4+A+B+260115:1430+R1~UNH+M1+ORDERS:D:96A:UN~UNT+2+M1~UNZ+1+R1~"
	rep := Lint("una.edi", []byte(body), Options{})
	requireClean(t, rep)
}

func TestEdifactReleaseCharacter(t *testing.T) {
	// "?'" inside an element is a released terminator, not the end of the
	// segment, and "?+" is a released element separator, not a split point.
	body := "UNA:+.? '" +
		"UNB+UNOA:4+A+B+260115:1430+R?'1'" +
		"UNH+M1+ORDERS:D:96A:UN'" +
		"FTX+ACB++allowed?+priced'" +
		"UNT+3+M1'" +
		"UNZ+1+R?'1'"
	rep := Lint("release.edi", []byte(body), Options{})
	requireClean(t, rep)
}

func TestEdifactServiceStringDefects(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"truncated UNA", "UNA:+.?", "fixed at nine"},
		{"colliding separators", "UNA::.? 'UNB+UNOA:4+A+B+260115:1430+R1'UNZ+0+R1'",
			"same character"},
		{"alphanumeric separator", "UNA:a.? 'UNB+UNOA:4+A+B+260115:1430+R1'UNZ+0+R1'",
			"alphanumeric"},
		{"bad decimal mark", "UNA:+;? 'UNB+UNOA:4+A+B+260115:1430+R1'UNZ+0+R1'",
			"decimal mark"},
		{"UNA after the interchange started", "UNB+UNOA:4+A+B+260115:1430+R1'UNA:+.? 'UNZ+0+R1'",
			"very first thing"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Lint("una.edi", []byte(tc.body), Options{})
			f := firstOf(rep, RuleEdifactServiceString)
			if f == nil {
				t.Fatalf("expected %s, got %v", RuleEdifactServiceString, ruleNames(rep))
			}
			if !strings.Contains(f.Message, tc.want) {
				t.Errorf("message %q does not mention %q", f.Message, tc.want)
			}
		})
	}
}

func TestEdifactTruncatedFinalSegment(t *testing.T) {
	body := "UNB+UNOA:4+A+B+260115:1430+R1'UNH+M1+ORDERS:D:96A:UN'UNT+2+M1'UNZ+1+R1"
	rep := Lint("truncated.edi", []byte(body), Options{})
	f := firstOf(rep, RuleEdifactSegment)
	if f == nil {
		t.Fatalf("expected %s for the unterminated UNZ, got %v", RuleEdifactSegment, ruleNames(rep))
	}
	if f.Record != "UNZ" {
		t.Errorf("record = %q, want UNZ", f.Record)
	}
}

func TestEdifactForcedFormatWithoutUNB(t *testing.T) {
	// Format forced to edifact with no envelope in sight degrades to lines, so
	// the character and terminator checks still run, and says why.
	rep := Lint("not.edi", []byte("HDR|A|B\nDTL|1|2\n"), Options{Format: FormatEdifact})
	f := firstOf(rep, RuleEdifactNesting)
	if f == nil {
		t.Fatalf("expected %s, got %v", RuleEdifactNesting, ruleNames(rep))
	}
	if !strings.Contains(f.Message, "no UNB segment") {
		t.Errorf("message %q should say no UNB was found", f.Message)
	}
}

func TestEdifactDetection(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Format
	}{
		{"UNA service string", "UNA:+.? 'UNB+UNOA:4+A+B+260115:1430+R1'", FormatEdifact},
		{"bare UNB", "UNB+UNOA:4+A+B+260115:1430+R1'", FormatEdifact},
		{"a delimited file whose first field starts with UNA", "UNAVAILABLE|1|2\nUNASSIGNED|3|4\nUNAUDITED|5|6\n", FormatDelimited},
		{"a delimited file whose first field starts with UNB", "UNBALANCED,1,2\nUNBOUNDED,3,4\nUNBRANDED,5,6\n", FormatDelimited},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Detect([]byte(tc.input), Options{}); got != tc.want {
				t.Errorf("Detect = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestEdifactDuplicateControlReference(t *testing.T) {
	type at struct {
		record string
		line   int
	}
	unb := func(ref string) string { return "UNB+UNOA:4+A+B+260115:1430+" + ref + "'\n" }
	unz := func(n, ref string) string { return "UNZ+" + n + "+" + ref + "'\n" }
	ung := func(ref string) string { return "UNG+ORDERS+A+B+260115:1430+" + ref + "+UN+D:96A'\n" }
	une := func(n, ref string) string { return "UNE+" + n + "+" + ref + "'\n" }
	msg := func(ref string) string { return "UNH+" + ref + "+ORDERS:D:96A:UN'\nUNT+2+" + ref + "'\n" }
	tests := []struct {
		name string
		body string
		want []at
	}{
		{"distinct references", unb("R1") + msg("M1") + msg("M2") + unz("2", "R1") +
			unb("R2") + ung("G1") + msg("M1") + une("1", "G1") + ung("G2") + msg("M1") + une("1", "G2") +
			unz("2", "R2"), nil},
		{"interchange reference", unb("R1") + msg("M1") + unz("1", "R1") +
			unb("R1") + msg("M1") + unz("1", "R1"), []at{{"UNB", 5}}},
		{"group reference", unb("R1") + ung("G1") + msg("M1") + une("1", "G1") +
			ung("G1") + msg("M2") + une("1", "G1") + unz("2", "R1"), []at{{"UNG", 6}}},
		{"grouped message reference", unb("R1") + ung("G1") + msg("M1") + msg("M1") + une("2", "G1") +
			unz("1", "R1"), []at{{"UNH", 5}}},
		{"ungrouped message reference", unb("R1") + msg("M1") + msg("M2") + msg("M1") + unz("3", "R1"),
			[]at{{"UNH", 6}}},
		{"message reference in two interchanges", unb("R1") + msg("M1") + unz("1", "R1") +
			unb("R2") + msg("M1") + unz("1", "R2"), nil},
		{"message reference in two groups", unb("R1") + ung("G1") + msg("M1") + une("1", "G1") +
			ung("G2") + msg("M1") + une("1", "G2") + unz("2", "R1"), nil},
		{"group reference in two interchanges", unb("R1") + ung("G1") + msg("M1") + une("1", "G1") + unz("1", "R1") +
			unb("R2") + ung("G1") + msg("M1") + une("1", "G1") + unz("1", "R2"), nil},
		{"empty references", unb("") + ung("") + msg("") + msg("") + une("2", "") + ung("") + une("0", "") +
			unz("2", "") + unb("") + unz("0", ""), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			mem := Lint("stream", data, Options{})
			streamed, err := LintReader("stream", bytes.NewReader(data), Options{})
			if err != nil {
				t.Fatalf("LintReader: %v", err)
			}
			for api, rep := range map[string]*Report{"Lint": mem, "LintReader": streamed} {
				if rep.Format != FormatEdifact {
					t.Fatalf("%s: format = %s, want %s", api, rep.Format, FormatEdifact)
				}
				var got []at
				for _, f := range rep.Findings {
					if f.Rule != RuleEdifactDupReference {
						continue
					}
					if f.Severity != SeverityError || !strings.Contains(f.Message, "already used by record") {
						t.Errorf("%s: unexpected finding %+v", api, f)
					}
					got = append(got, at{f.Record, f.Line})
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s: %s errors at %v, want %v", api, RuleEdifactDupReference, got, tc.want)
				}
				if tc.want != nil && len(rep.Findings) != len(tc.want) {
					t.Errorf("%s: want only %s, got %+v", api, RuleEdifactDupReference, rep.Findings)
				}
			}
			compareStreamReport(t, data, Options{}, streamed)
		})
	}
}

// UNG closes a message left open, so the UNH that lost its UNT is reported on
// its own line and a later UNT cannot pair with it.
func TestEdifactUNGClosesOpenUNH(t *testing.T) {
	data := []byte("UNB+UNOA:4+A+B+260115:1430+R1'\n" +
		"UNG+ORDERS+A+B+260115:1430+G1+UN+D:96A'\n" +
		"UNH+M1+ORDERS:D:96A:UN'\nBGM+220+PO1'\n" +
		"UNG+ORDERS+A+B+260115:1430+G2+UN+D:96A'\n" +
		"UNT+3+M1'\nUNE+0+G2'\nUNZ+2+R1'\n")
	type at struct {
		record string
		line   int
	}
	mem := Lint("stream", data, Options{})
	streamed, err := LintReader("stream", bytes.NewReader(data), Options{})
	if err != nil {
		t.Fatalf("LintReader: %v", err)
	}
	for api, rep := range map[string]*Report{"Lint": mem, "LintReader": streamed} {
		var unclosed []at
		var onUNT []string
		for _, f := range rep.Findings {
			if f.Rule == RuleEdifactUnclosed {
				unclosed = append(unclosed, at{f.Record, f.Line})
			}
			if f.Line == 6 {
				onUNT = append(onUNT, f.Rule)
			}
		}
		if want := []at{{"UNG", 2}, {"UNH", 3}}; !reflect.DeepEqual(unclosed, want) {
			t.Errorf("%s: %s findings at %v, want %v", api, RuleEdifactUnclosed, unclosed, want)
		}
		if want := []string{RuleEdifactUnopened}; !reflect.DeepEqual(onUNT, want) {
			t.Errorf("%s: findings on the UNT line = %v, want %v", api, onUNT, want)
		}
	}
	compareStreamReport(t, data, Options{}, streamed)
}

// UNB closes a message or group left open between interchanges, so a later UNT
// or UNE is reported as unopened rather than paired with a header from before
// the UNB.
func TestEdifactUNBClosesStrayEnvelopes(t *testing.T) {
	const (
		unb2 = "UNB+UNOA:4+A+B+260115:1430+R2'\n"
		msg  = "UNH+M2+ORDERS:D:96A:UN'\nBGM+220+PO2'\n"
	)
	type at struct {
		record string
		line   int
	}
	tests := []struct {
		name     string
		body     string
		unclosed []at
		trailer  int // the UNT or UNE line
	}{
		{"stray UNH",
			"UNB+UNOA:4+A+B+260115:1430+R1'\nUNH+M1+ORDERS:D:96A:UN'\nBGM+220+PO1'\nUNT+3+M1'\nUNZ+1+R1'\n" +
				msg + unb2 + "UNT+3+M2'\nUNZ+0+R2'\n",
			[]at{{"UNH", 6}}, 9},
		{"stray UNG",
			"UNB+UNOA:4+A+B+260115:1430+R1'\nUNG+ORDERS+A+B+260115:1430+G1+UN+D:96A'\n" +
				"UNH+M1+ORDERS:D:96A:UN'\nBGM+220+PO1'\nUNT+3+M1'\nUNE+1+G1'\nUNZ+1+R1'\n" +
				"UNG+ORDERS+A+B+260115:1430+G2+UN+D:96A'\n" + unb2 +
				msg + "UNT+3+M2'\nUNE+1+G2'\nUNZ+1+R2'\n",
			[]at{{"UNG", 8}}, 13},
		{"stray UNG with an open UNH",
			"UNB+UNOA:4+A+B+260115:1430+R1'\nUNH+M1+ORDERS:D:96A:UN'\nBGM+220+PO1'\nUNT+3+M1'\nUNZ+1+R1'\n" +
				"UNG+ORDERS+A+B+260115:1430+G2+UN+D:96A'\n" + msg + unb2 + "UNT+3+M2'\nUNZ+0+R2'\n",
			[]at{{"UNG", 6}, {"UNH", 7}}, 10},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			mem := Lint("stream", data, Options{})
			streamed, err := LintReader("stream", bytes.NewReader(data), Options{})
			if err != nil {
				t.Fatalf("LintReader: %v", err)
			}
			for api, rep := range map[string]*Report{"Lint": mem, "LintReader": streamed} {
				var unclosed []at
				var onTrailer []string
				for _, f := range rep.Findings {
					if f.Rule == RuleEdifactUnclosed {
						unclosed = append(unclosed, at{f.Record, f.Line})
					}
					if f.Line == tc.trailer {
						onTrailer = append(onTrailer, f.Rule)
					}
				}
				if !reflect.DeepEqual(unclosed, tc.unclosed) {
					t.Errorf("%s: %s findings at %v, want %v", api, RuleEdifactUnclosed, unclosed, tc.unclosed)
				}
				if want := []string{RuleEdifactUnopened}; !reflect.DeepEqual(onTrailer, want) {
					t.Errorf("%s: findings on the trailer line = %v, want %v", api, onTrailer, want)
				}
			}
			compareStreamReport(t, data, Options{}, streamed)
		})
	}
}

func TestEdifactInterchangeDateTime(t *testing.T) {
	tests := []struct {
		name   string
		s004   string
		want   []string // Actual of each EL7011 finding, in order
		reason string
	}{
		{"impossible date", "269932:1430", []string{"269932"}, "month 99"},
		{"impossible day", "20260230:1430", []string{"20260230"}, "day 30 is out of range for month 02"},
		{"impossible time", "260115:2599", []string{"2599"}, "hour 25"},
		{"impossible minute", "260115:1260", []string{"1260"}, "minute 60"},
		{"both impossible", "269932:2599", []string{"269932", "2599"}, ""},
		{"wrong-length date", "26011:1430", []string{"26011"}, "expected 6 or 8 digits"},
		{"non-digit time", "260115:14h3", []string{"14h3"}, "contains non-digit characters"},
		{"non-digit date", "2601a5:1430", []string{"2601a5"}, "contains non-digit characters"},
		{"wrong-length time", "260115:143", []string{"143"}, "expected 4 digits, got 3"},
		{"valid 8-digit date", "20260115:1430", nil, ""},
		{"valid 6-digit date", "260115:1430", nil, ""},
		{"leap day", "20240229:0000", nil, ""},
		{"YY leap day in 2000", "000229:2359", nil, ""},
		{"empty element", "", nil, ""},
		{"empty date", ":1430", nil, ""},
		{"empty time", "260115:", nil, ""},
		{"no time component", "260115", nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := "UNB+UNOA:4+A+B+" + tc.s004 + "+R1'UNH+M1+ORDERS:D:96A:UN'BGM+220+1+9'UNT+3+M1'UNZ+1+R1'"
			rep := Lint("dt.edi", []byte(body), Options{})
			var got []string
			for _, f := range rep.Findings {
				if f.Rule != RuleEdifactDateTime {
					t.Errorf("unexpected finding %s: %s", f.Rule, f.Message)
					continue
				}
				if f.Record != "UNB" || f.Line != 1 || f.Severity != SeverityError {
					t.Errorf("finding at %s line %d severity %s", f.Record, f.Line, f.Severity)
				}
				if tc.reason != "" && !strings.Contains(f.Message, tc.reason) {
					t.Errorf("message %q lacks %q", f.Message, tc.reason)
				}
				got = append(got, f.Actual)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("EL7011 actuals = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEdifactDateTimeUsesDeclaredComponentSeparator(t *testing.T) {
	body := "UNA*+.? 'UNB+UNOA*4+A+B+261332*1430+R1'UNH+M1+ORDERS*D*96A*UN'BGM+220+1+9'UNT+3+M1'UNZ+1+R1'"
	rep := Lint("dt.edi", []byte(body), Options{})
	if n := countRule(rep, RuleEdifactDateTime); n != 1 || rep.Summary.Total != 1 {
		t.Errorf("want one %s, got %v", RuleEdifactDateTime, ruleNames(rep))
	}
}
