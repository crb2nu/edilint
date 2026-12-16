package edilint

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestHL7BatchCleanFixtureIsClean(t *testing.T) {
	rep := lintFixture(t, "hl7v2_batch_clean.hl7", Options{})
	if rep.Format != FormatHL7v2 {
		t.Fatalf("format = %s, want %s", rep.Format, FormatHL7v2)
	}
	requireClean(t, rep)
}

func TestHL7BatchBrokenFixture(t *testing.T) {
	// The fixture plants exactly one instance of each defect: a header whose
	// encoding characters disagree, a BTS-1 that over-declares, a message
	// stranded outside any batch, and an FTS-1 that over-declares.
	rep := lintFixture(t, "hl7v2_batch_broken.hl7", Options{})

	for _, rule := range []string{
		RuleBatchSeparator, RuleBatchMessageCount, RuleBatchStrayMessage, RuleBatchFileCount,
	} {
		if n := countRule(rep, rule); n != 1 {
			t.Errorf("%s occurs %d time(s), want 1: %v", rule, n, ruleNames(rep))
		}
	}
	if rep.Summary.Total != 4 {
		t.Errorf("total = %d, want the 4 planted defects: %v", rep.Summary.Total, ruleNames(rep))
	}

	// The count mismatch quotes what it recounted.
	if f := firstOf(rep, RuleBatchMessageCount); f != nil {
		if f.Expected != "3" || f.Actual != "2" {
			t.Errorf("message count expected/actual = %q/%q, want 3/2", f.Expected, f.Actual)
		}
	}
}

func TestHL7BatchPairing(t *testing.T) {
	// Envelope pairing defects, each built in memory from a minimal file.
	msh := "MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08|M1|P|2.5.1\n"
	tests := []struct {
		name string
		body string
		rule string
	}{
		{"BTS without BHS", msh + "BTS|1\n", RuleBatchUnopened},
		{"FTS without FHS", msh + "FTS|0\n", RuleBatchUnopened},
		{"BHS never closed", "BHS|^~\\&|A|B|C|D\n" + msh, RuleBatchUnclosed},
		{"FHS never closed", "FHS|^~\\&|A|B|C|D\nBHS|^~\\&|A|B|C|D\n" + msh + "BTS|1\n", RuleBatchUnclosed},
		{"second BHS while one is open", "BHS|^~\\&|A|B|C|D\n" + msh + "BHS|^~\\&|A|B|C|D\n" + msh +
			"BTS|1\n", RuleBatchUnclosed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Lint("batch.hl7", []byte(tc.body), Options{})
			if firstOf(rep, tc.rule) == nil {
				t.Errorf("expected %s, got %v", tc.rule, ruleNames(rep))
			}
		})
	}
}

func TestHL7BareMessagesAreNotABatch(t *testing.T) {
	// A stream of plain messages is valid without any batch envelope: no
	// pairing findings, no stray-message findings.
	msh := "MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08|M%d|P|2.5.1\n"
	body := strings.Replace(msh, "M%d", "M1", 1) + strings.Replace(msh, "M%d", "M2", 1)
	rep := Lint("bare.hl7", []byte(body), Options{})
	for _, f := range rep.Findings {
		if strings.HasPrefix(f.Rule, ClassHL7Batch+".") {
			t.Errorf("a bare message stream must produce no batch findings, got %s", f.Rule)
		}
	}

	rep = lintFixture(t, "hl7v2_clean.hl7", Options{})
	for _, f := range rep.Findings {
		if strings.HasPrefix(f.Rule, ClassHL7Batch+".") {
			t.Errorf("the single-message fixture must produce no batch findings, got %s", f.Rule)
		}
	}
}

func TestHL7BatchCountFields(t *testing.T) {
	batch := func(bts string) string {
		return "BHS|^~\\&|A|B|C|D\n" +
			"MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08|M1|P|2.5.1\n" +
			bts + "\n"
	}
	tests := []struct {
		name string
		body string
		rule string
		want bool
	}{
		{"empty BTS-1 is optional and verifies nothing", batch("BTS|"), RuleBatchMessageCount, false},
		{"missing BTS-1 verifies nothing", batch("BTS"), RuleBatchMessageCount, false},
		{"matching BTS-1 is clean", batch("BTS|1"), RuleBatchMessageCount, false},
		{"wrong BTS-1 is reported", batch("BTS|9"), RuleBatchMessageCount, true},
		{"non-numeric BTS-1 is reported", batch("BTS|lots"), RuleBatchMessageCount, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Lint("batch.hl7", []byte(tc.body), Options{})
			if got := firstOf(rep, tc.rule) != nil; got != tc.want {
				t.Errorf("finding %s = %v, want %v: %v", tc.rule, got, tc.want, ruleNames(rep))
			}
		})
	}
}

func TestHL7HeaderSeparatorConsistency(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{
			"differing field separator",
			"MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08|M1|P|2.5.1\n" +
				"MSH#^~\\&#A#B#C#D#20260115143100##ADT^A08#M2#P#2.5.1\n",
			true,
		},
		{
			"differing encoding characters",
			"MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08|M1|P|2.5.1\n" +
				"MSH|#~\\&|A|B|C|D|20260115143100||ADT^A08|M2|P|2.5.1\n",
			true,
		},
		{
			"malformed encoding characters: too short",
			"MSH|^~\\|A|B|C|D|20260115143000||ADT^A08|M1|P|2.5.1\n",
			true,
		},
		{
			"malformed encoding characters: duplicate",
			"MSH|^~^&|A|B|C|D|20260115143000||ADT^A08|M1|P|2.5.1\n",
			true,
		},
		{
			"the truncation character of v2.7 is valid",
			"MSH|^~\\&#|A|B|C|D|20260115143000||ADT^A08|M1|P|2.7\n",
			false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Lint("sep.hl7", []byte(tc.body), Options{})
			if got := firstOf(rep, RuleBatchSeparator) != nil; got != tc.want {
				t.Errorf("finding %s = %v, want %v: %v", RuleBatchSeparator, got, tc.want, ruleNames(rep))
			}
		})
	}
}

func TestHL7EncodingAlphanumeric(t *testing.T) {
	msh := func(enc string) string {
		return "MSH|" + enc + "|A|B|C|D|20260115143000||ADT^A08|M1|P|2.7\n"
	}
	tests := []struct {
		name   string
		body   string
		record string
		char   string
	}{
		{"letter as the component character", msh(`A~\&`), "MSH", `"A"`},
		{"digit as the truncation character", msh(`^~\&9`), "MSH", `"9"`},
		{"several alphanumerics are reported once", msh(`ab\&`), "MSH", `"a"`},
		{
			"letter in an FHS",
			"FHS|^x\\&|A|B|C|D|20260115143000||||F1\n" + msh(`^x\&`) + "FTS|1\n",
			"FHS", `"x"`,
		},
		{
			"digit in a BHS",
			"BHS|^~1&|A|B|C|D|20260115143000||||B1\n" + msh(`^~1&`) + "BTS|1\n",
			"BHS", `"1"`,
		},
		{"conventional characters are clean", msh(`^~\&`), "", ""},
		{"unusual punctuation is clean", msh(`$%*!`), "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Lint("enc.hl7", []byte(tc.body), Options{})
			var got []Finding
			for _, f := range rep.Findings {
				if f.Rule == RuleBatchSeparator && f.Record == tc.record {
					got = append(got, f)
				}
			}
			if tc.record == "" {
				if n := countRule(rep, RuleBatchSeparator); n != 0 {
					t.Fatalf("%s findings = %d, want 0: %v", RuleBatchSeparator, n, ruleNames(rep))
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("%s findings on %s = %d, want 1: %v", RuleBatchSeparator, tc.record, len(got), ruleNames(rep))
			}
			f := got[0]
			if !strings.Contains(f.Message, tc.char+" is a letter or digit") {
				t.Errorf("message %q does not name %s as a letter or digit", f.Message, tc.char)
			}
			if f.Severity != SeverityError || f.Expected != `^~\&` {
				t.Errorf("severity %v, expected %q; want error, %q", f.Severity, f.Expected, `^~\&`)
			}
		})
	}
}

func TestHL7BatchDuplicateControlID(t *testing.T) {
	fhs := func(id string) string { return "FHS|^~\\&|A|B|C|D|20260115143000||||" + id + "\n" }
	bhs := func(id string) string { return "BHS|^~\\&|A|B|C|D|20260115143000||||" + id + "\n" }
	msh := func(id string) string {
		return "MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08|" + id + "|P|2.5.1\n"
	}
	type at struct {
		Record string
		Line   int
		Actual string
		First  string
	}
	tests := []struct {
		name  string
		body  string
		want  []at
		stray bool
	}{
		{"repeated MSH-10 in one batch",
			fhs("F1") + bhs("B1") + msh("M1") + msh("M2") + msh("M1") + "BTS|3\nFTS|1\n",
			[]at{{"MSH", 5, "M1", "record 3"}}, false},
		{"same MSH-10 in two batches",
			fhs("F1") + bhs("B1") + msh("M1") + "BTS|1\n" + bhs("B2") + msh("M1") + "BTS|1\nFTS|2\n",
			nil, false},
		{"repeated BHS-11 in one file",
			fhs("F1") + bhs("B1") + msh("M1") + "BTS|1\n" + bhs("B1") + msh("M2") + "BTS|1\nFTS|2\n",
			[]at{{"BHS", 5, "B1", "record 2"}}, false},
		{"same BHS-11 in two files",
			fhs("F1") + bhs("B1") + msh("M1") + "BTS|1\nFTS|1\n" + fhs("F2") + bhs("B1") + msh("M2") + "BTS|1\nFTS|1\n",
			nil, false},
		{"empty MSH-10 and BHS-11",
			fhs("F1") + bhs("") + msh("") + msh("") + "BTS|2\n" + bhs("") + msh("M1") + "BTS|1\nFTS|2\n",
			nil, false},
		{"stray MSH repeats a batch message",
			fhs("F1") + bhs("B1") + msh("M1") + "BTS|1\n" + msh("M1") + "FTS|1\n",
			nil, true},
		{"no batch envelope",
			msh("M1") + msh("M1"),
			nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			mem := Lint("batch.hl7", data, Options{})
			streamed, err := LintReader("batch.hl7", bytes.NewReader(data), Options{})
			if err != nil {
				t.Fatalf("LintReader: %v", err)
			}
			for api, rep := range map[string]*Report{"Lint": mem, "LintReader": streamed} {
				var got []at
				for _, f := range rep.Findings {
					if f.Rule != RuleBatchDuplicateControlID {
						continue
					}
					if f.Severity != SeverityWarning {
						t.Errorf("%s: severity = %s, want warning", api, f.Severity)
					}
					first := ""
					if i := strings.Index(f.Message, "record "); i >= 0 {
						first = strings.Fields(f.Message[i:])[0] + " " + strings.Fields(f.Message[i:])[1]
					}
					got = append(got, at{f.Record, f.Line, f.Actual, first})
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s: %s findings %+v, want %+v", api, RuleBatchDuplicateControlID, got, tc.want)
				}
				if stray := firstOf(rep, RuleBatchStrayMessage) != nil; stray != tc.stray {
					t.Errorf("%s: %s = %v, want %v", api, RuleBatchStrayMessage, stray, tc.stray)
				}
			}
		})
	}
}

func TestHL7BatchMissingControlID(t *testing.T) {
	fhs := func(id string) string { return "FHS|^~\\&|A|B|C|D|20260115143000||||" + id + "\n" }
	bhs := func(id string) string { return "BHS|^~\\&|A|B|C|D|20260115143000||||" + id + "\n" }
	msh := func(id string) string {
		return "MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08|" + id + "|P|2.5.1\n"
	}
	type at struct {
		Record string
		Line   int
	}
	tests := []struct {
		name  string
		body  string
		want  []at
		stray bool
	}{
		{"empty MSH-10 in a batch",
			fhs("F1") + bhs("B1") + msh("M1") + msh("") + "BTS|2\nFTS|1\n",
			[]at{{"MSH", 4}}, false},
		{"whitespace-only MSH-10",
			fhs("F1") + bhs("B1") + msh("  ") + "BTS|1\nFTS|1\n",
			[]at{{"MSH", 3}}, false},
		{"truncated MSH without MSH-10",
			fhs("F1") + bhs("B1") + "MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08\n" + "BTS|1\nFTS|1\n",
			[]at{{"MSH", 3}}, false},
		{"empty BHS-11",
			fhs("F1") + bhs("") + msh("M1") + "BTS|1\nFTS|1\n",
			[]at{{"BHS", 2}}, false},
		{"two empty MSH-10 in one batch",
			fhs("F1") + bhs("B1") + msh("") + msh("") + "BTS|2\nFTS|1\n",
			[]at{{"MSH", 3}, {"MSH", 4}}, false},
		{"empty MSH-10 on a stray message",
			fhs("F1") + bhs("B1") + msh("M1") + "BTS|1\n" + msh("") + "FTS|1\n",
			nil, true},
		{"no batch envelope",
			msh("") + msh(""),
			nil, false},
		{"empty FHS-11",
			fhs("") + bhs("B1") + msh("M1") + "BTS|1\nFTS|1\n",
			nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			mem := Lint("batch.hl7", data, Options{})
			streamed, err := LintReader("batch.hl7", bytes.NewReader(data), Options{})
			if err != nil {
				t.Fatalf("LintReader: %v", err)
			}
			for api, rep := range map[string]*Report{"Lint": mem, "LintReader": streamed} {
				var got []at
				for _, f := range rep.Findings {
					switch f.Rule {
					case RuleBatchMissingControlID:
						if f.Severity != SeverityWarning {
							t.Errorf("%s: severity = %s, want warning", api, f.Severity)
						}
						got = append(got, at{f.Record, f.Line})
					case RuleBatchDuplicateControlID:
						t.Errorf("%s: unexpected %s finding %+v", api, f.Rule, f)
					}
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s: %s findings %+v, want %+v", api, RuleBatchMissingControlID, got, tc.want)
				}
				if stray := firstOf(rep, RuleBatchStrayMessage) != nil; stray != tc.stray {
					t.Errorf("%s: %s = %v, want %v", api, RuleBatchStrayMessage, stray, tc.stray)
				}
			}
		})
	}
}

func TestHL7BatchFHSClosesOpenBatch(t *testing.T) {
	fhs := func(id string) string { return "FHS|^~\\&|A|B|C|D|20260115143000||||" + id + "\n" }
	bhs := func(id string) string { return "BHS|^~\\&|A|B|C|D|20260115143000||||" + id + "\n" }
	msh := func(id string) string {
		return "MSH|^~\\&|A|B|C|D|20260115143000||ADT^A08|" + id + "|P|2.5.1\n"
	}
	type at struct {
		Rule   string
		Record string
		Line   int
	}
	tests := []struct {
		name string
		body string
		want []at
	}{
		// The first batch and its file are both left open, and the first
		// batch is reported once; the second file's message is not counted
		// into it, so BTS-1 agrees with its own batch. Findings come back in
		// line order.
		{"FHS while a batch is open",
			fhs("F1") + bhs("B1") + msh("M1") + fhs("F2") + bhs("B2") + msh("M2") + "BTS|1\nFTS|1\n",
			[]at{{RuleBatchUnclosed, "FHS", 1}, {RuleBatchUnclosed, "BHS", 2}}},
		// Without a BHS of its own to close the first batch, the second
		// file's message used to join it silently and BTS-1 was checked
		// against both files' messages.
		{"FHS while a batch is open, message before the next BHS",
			fhs("F1") + bhs("B1") + msh("M1") + fhs("F2") + msh("M2") + bhs("B2") + msh("M3") + "BTS|1\nFTS|1\n",
			[]at{{RuleBatchUnclosed, "FHS", 1}, {RuleBatchUnclosed, "BHS", 2}, {RuleBatchStrayMessage, "MSH", 5}}},
		{"FHS while a batch is open, BTS in the next file",
			fhs("F1") + bhs("B1") + msh("M1") + fhs("F2") + msh("M2") + "BTS|1\nFTS|0\n",
			[]at{{RuleBatchUnclosed, "FHS", 1}, {RuleBatchUnclosed, "BHS", 2}, {RuleBatchStrayMessage, "MSH", 5},
				{RuleBatchUnopened, "BTS", 6}}},
		{"two well-formed files",
			fhs("F1") + bhs("B1") + msh("M1") + "BTS|1\nFTS|1\n" + fhs("F2") + bhs("B2") + msh("M2") + "BTS|1\nFTS|1\n",
			nil},
		{"file with no BHS",
			fhs("F1") + msh("M1") + "FTS|0\n",
			[]at{{RuleBatchStrayMessage, "MSH", 2}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Lint("batch.hl7", []byte(tc.body), Options{})
			var got []at
			for _, f := range rep.Findings {
				got = append(got, at{f.Rule, f.Record, f.Line})
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("findings = %+v, want %+v", got, tc.want)
			}
		})
	}
}
