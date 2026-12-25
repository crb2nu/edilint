package edilint

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// isa builds a structurally valid 106-character ISA with the given control
// number, date and time so envelope tests can vary one element at a time.
func isa(control, date, time string) string {
	return "ISA*00*          *00*          *ZZ*NORTHGATEHEALTH*ZZ*VALEMEDGROUP   *" +
		date + "*" + time + "*^*00501*" + control + "*0*P*:~"
}

// interchange wraps segments in a matching ISA/GS/IEA/GE envelope.
func interchange(segments ...string) string {
	head := isa("000000001", "260115", "1430") + "\n" +
		"GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*1*X*005010X221A1~\n"
	tail := "GE*1*1~\nIEA*1*000000001~\n"
	return head + strings.Join(segments, "\n") + "\n" + tail
}

func TestX12CleanEnvelope(t *testing.T) {
	rep := lintFixture(t, "835_clean.x12", Options{})
	if rep.Format != FormatX12 {
		t.Fatalf("format = %s, want %s", rep.Format, FormatX12)
	}
	requireClean(t, rep)
}

func TestX12EnvelopeIntegrity(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantRule string
		wantMsg  string
	}{
		{
			name:     "SE01 disagrees with the recounted segments",
			input:    interchange("ST*835*0001~", "BPR*I*100.00*C*ACH*CCP~", "SE*9*0001~"),
			wantRule: RuleSegmentCount,
			wantMsg:  "declares 9 segment(s) from ST through SE inclusive but the file contains 3",
		},
		{
			name:     "SE02 does not match ST02",
			input:    interchange("ST*835*0001~", "BPR*I*100.00*C*ACH*CCP~", "SE*3*0002~"),
			wantRule: RuleControlNumber,
			wantMsg:  `ST02 is "0001" but the matching SE02 is "0002"`,
		},
		{
			name: "leading-zero drift is only a warning",
			input: interchange("ST*835*0001~", "BPR*I*100.00*C*ACH*CCP~", "SE*3*1~") +
				"",
			wantRule: RuleControlNumber,
			wantMsg:  "numerically equal but not identical",
		},
		{
			name:     "ST without SE",
			input:    interchange("ST*835*0001~", "BPR*I*100.00*C*ACH*CCP~"),
			wantRule: RuleUnclosed,
			wantMsg:  "ST is never closed by a matching SE",
		},
		{
			name: "SE without ST",
			input: isa("000000001", "260115", "1430") + "\n" +
				"GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*1*X*005010X221A1~\n" +
				"SE*2*0001~\nGE*0*1~\nIEA*1*000000001~\n",
			wantRule: RuleUnopened,
			wantMsg:  "SE appears without a preceding ST",
		},
		{
			name: "ST outside a functional group",
			input: isa("000000001", "260115", "1430") + "\n" +
				"ST*835*0001~\nSE*2*0001~\nIEA*0*000000001~\n",
			wantRule: RuleEnvelopeNesting,
			wantMsg:  "ST appears outside a GS functional group",
		},
		{
			name: "GE01 disagrees with the transaction sets present",
			input: isa("000000001", "260115", "1430") + "\n" +
				"GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*1*X*005010X221A1~\n" +
				"ST*835*0001~\nSE*2*0001~\nGE*4*1~\nIEA*1*000000001~\n",
			wantRule: RuleGroupCount,
			wantMsg:  "GE01 declares 4 transaction set(s) (ST) but the file contains 1",
		},
		{
			name: "IEA01 disagrees with the functional groups present",
			input: isa("000000001", "260115", "1430") + "\n" +
				"GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*1*X*005010X221A1~\n" +
				"ST*835*0001~\nSE*2*0001~\nGE*1*1~\nIEA*3*000000001~\n",
			wantRule: RuleInterchangeCount,
			wantMsg:  "IEA01 declares 3 functional group(s) (GS) but the file contains 1",
		},
		{
			name: "IEA02 does not match ISA13",
			input: isa("000000001", "260115", "1430") + "\n" +
				"GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*1*X*005010X221A1~\n" +
				"ST*835*0001~\nSE*2*0001~\nGE*1*1~\nIEA*1*000000042~\n",
			wantRule: RuleControlNumber,
			wantMsg:  `ISA13 is "000000001" but the matching IEA02 is "000000042"`,
		},
		{
			name: "segments after the interchange closes",
			input: isa("000000001", "260115", "1430") + "\n" +
				"GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*1*X*005010X221A1~\n" +
				"ST*835*0001~\nSE*2*0001~\nGE*1*1~\nIEA*1*000000001~\nBPR*I*100.00*C*ACH*CCP~\n",
			wantRule: RuleEnvelopeTrailing,
			wantMsg:  "appears outside any interchange",
		},
		{
			name:     "ISA shorter than 106 characters",
			input:    "ISA*00*  *00*  *ZZ*SENDER*ZZ*RECEIVER*260115*1430*^*00501*000000001*0*P*:~\nIEA*0*000000001~\n",
			wantRule: RuleISALength,
			wantMsg:  "X12 fixes it at 106",
		},
		{
			name:  "non-numeric trailer count",
			input: interchange("ST*835*0001~", "BPR*I*100.00*C*ACH*CCP~", "SE*THREE*0001~"),

			wantRule: RuleSegmentCount,
			wantMsg:  "not a number",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Lint("test", []byte(tc.input), Options{})
			f := firstOf(rep, tc.wantRule)
			if f == nil {
				t.Fatalf("expected a %s finding, got %v", tc.wantRule, ruleNames(rep))
			}
			if !strings.Contains(f.Message, tc.wantMsg) {
				t.Errorf("message = %q\nwant it to contain %q", f.Message, tc.wantMsg)
			}
		})
	}
}

func TestX12EnvelopeFixtures(t *testing.T) {
	rep := lintFixture(t, "835_envelope_broken.x12", Options{})
	requireRule(t, rep, RuleSegmentCount, 1)
	requireRule(t, rep, RuleGroupCount, 1)
	requireRule(t, rep, RuleControlNumber, 2) // SE02 vs ST02 and IEA02 vs ISA13
}

func TestX12DuplicateControlNumbers(t *testing.T) {
	t.Run("within a file", func(t *testing.T) {
		rep := lintFixture(t, "835_duplicate_control.x12", Options{})
		// One repeated ST02 inside a group, one repeated ISA13 in the file.
		requireRule(t, rep, RuleDupControl, 2)
	})

	t.Run("across files in one run", func(t *testing.T) {
		body := readFixture(t, "835_clean.x12")
		seen := map[string]string{}
		opts := Options{SeenISA13: seen}

		first := Lint("monday.x12", body, opts)
		requireClean(t, first)

		second := Lint("tuesday.x12", body, opts)
		f := firstOf(second, RuleDupControl)
		if f == nil {
			t.Fatalf("expected a duplicate ISA13 across files, got %v", ruleNames(second))
		}
		if !strings.Contains(f.Message, "monday.x12") {
			t.Errorf("message should name the earlier file, got %q", f.Message)
		}
	})

	t.Run("repeated ST02 inside one open group", func(t *testing.T) {
		input := isa("000000001", "260115", "1430") + "\n" +
			"GS*HP*A*B*20260115*1430*1*X*005010X222A1~\n" +
			"ST*837*0001~\nSE*2*0001~\nST*837*0001~\nSE*2*0001~\nGE*2*1~\n" +
			"IEA*1*000000001~\n"
		rep := Lint("test", []byte(input), Options{})
		requireRule(t, rep, RuleDupControl, 1)
		requireRule(t, rep, RuleEnvelopeNesting, 0)
	})

	t.Run("ST after GE is not checked against the closed group", func(t *testing.T) {
		input := isa("000000001", "260115", "1430") + "\n" +
			"GS*HP*A*B*20260115*1430*1*X*005010X222A1~\n" +
			"ST*837*0001~\nSE*2*0001~\nGE*1*1~\n" +
			"ST*837*0001~\nSE*2*0001~\nIEA*1*000000001~\n"
		rep := Lint("test", []byte(input), Options{})
		requireRule(t, rep, RuleDupControl, 0)
		requireRule(t, rep, RuleGroupCount, 0) // GE01=1 still matches the closed group
		requireRule(t, rep, RuleEnvelopeNesting, 1)
		if f := firstOf(rep, RuleEnvelopeNesting); !strings.Contains(f.Message, "ST appears outside a GS functional group") {
			t.Errorf("message = %q", f.Message)
		}
	})

	t.Run("duplicate GS06 within an interchange", func(t *testing.T) {
		input := isa("000000001", "260115", "1430") + "\n" +
			"GS*HP*A*B*20260115*1430*7*X*005010X221A1~\nST*835*0001~\nSE*2*0001~\nGE*1*7~\n" +
			"GS*HP*A*B*20260115*1431*7*X*005010X221A1~\nST*835*0002~\nSE*2*0002~\nGE*1*7~\n" +
			"IEA*2*000000001~\n"
		rep := Lint("test", []byte(input), Options{})
		requireRule(t, rep, RuleDupControl, 1)
	})
}

func TestX12EnvelopeDateTime(t *testing.T) {
	tests := []struct {
		name    string
		date    string
		time    string
		wantMsg string
	}{
		{"valid", "260115", "1430", ""},
		{"leap day in a leap year", "240229", "0000", ""},
		{"last minute of the day", "260115", "2359", ""},
		{"month 13", "261301", "1430", "month 13 is out of range"},
		{"month 00", "260001", "1430", "month 00 is out of range"},
		{"day 32", "260132", "1430", "day 32 is out of range"},
		{"february 30", "260230", "1430", "day 30 is out of range for month 02"},
		{"non-leap february 29", "260229", "1430", "day 29 is out of range for month 02"},
		{"hour 24", "260115", "2400", "hour 24 is out of range"},
		{"minute 60", "260115", "1460", "minute 60 is out of range"},
		{"letters in the date", "26AB15", "1430", "expected 6 digits"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := isa("000000001", tc.date, tc.time) + "\nIEA*0*000000001~\n"
			rep := Lint("test", []byte(input), Options{})

			f := firstOf(rep, RuleDateTime)
			if tc.wantMsg == "" {
				if f != nil {
					t.Fatalf("expected no datetime finding, got %q", f.Message)
				}
				return
			}
			if f == nil {
				t.Fatalf("expected a datetime finding, got %v", ruleNames(rep))
			}
			if !strings.Contains(f.Message, tc.wantMsg) {
				t.Errorf("message = %q\nwant it to contain %q", f.Message, tc.wantMsg)
			}
		})
	}
}

func TestX12EnvelopeDateTimeFixture(t *testing.T) {
	rep := lintFixture(t, "835_bad_datetime.x12", Options{})
	// ISA09, ISA10, GS04 and GS05 are each invalid.
	requireRule(t, rep, RuleDateTime, 4)
}

func TestX12GS05AcceptsSeconds(t *testing.T) {
	input := isa("000000001", "260115", "1430") + "\n" +
		"GS*HP*A*B*20260115*143012*1*X*005010X221A1~\nST*835*0001~\nSE*2*0001~\nGE*1*1~\n" +
		"IEA*1*000000001~\n"
	rep := Lint("test", []byte(input), Options{})
	if f := firstOf(rep, RuleDateTime); f != nil {
		t.Fatalf("HHMMSS should be accepted, got %q", f.Message)
	}
}

func TestDeriveDelimsReadsISAPositions(t *testing.T) {
	body := readFixture(t, "835_clean.x12")
	d, ok := deriveDelims(body, 0)
	if !ok {
		t.Fatal("expected separators to be derivable")
	}
	if d.Element != '*' || d.SubElement != ':' || d.Segment != '~' || d.Repetition != '^' {
		t.Errorf("delims = %q %q %q %q, want * : ~ ^",
			d.Element, d.SubElement, d.Segment, d.Repetition)
	}
	if d.ISALen != 106 {
		t.Errorf("ISA length = %d, want 106", d.ISALen)
	}
	if d.Version != "00501" {
		t.Errorf("version = %q, want 00501", d.Version)
	}
}

func TestX12EmptyGroupAndTransactionControlNumbers(t *testing.T) {
	type at struct {
		rule   string
		record string
		line   int
	}
	head := isa("000000001", "260115", "1430") + "\n"
	gsLine := func(ctl string) string {
		return "GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*" + ctl + "*X*005010X221A1~\n"
	}
	tests := []struct {
		name string
		body string
		want []at
	}{
		{"empty GS06 and GE02",
			head + gsLine("") + "ST*835*0001~\nSE*2*0001~\nGE*1*~\nIEA*1*000000001~\n",
			[]at{{RuleEnvelopeMissingID, "GS", 2}}},
		{"empty ST02 and SE02",
			head + gsLine("1") + "ST*835*~\nSE*2*~\nGE*1*1~\nIEA*1*000000001~\n",
			[]at{{RuleEnvelopeMissingID, "ST", 3}}},
		{"whitespace-only GS06 and GE02",
			head + gsLine("   ") + "ST*835*0001~\nSE*2*0001~\nGE*1*   ~\nIEA*1*000000001~\n",
			[]at{{RuleEnvelopeMissingID, "GS", 2}}},
		{"whitespace-only ST02 and SE02",
			head + gsLine("1") + "ST*835*  ~\nSE*2*  ~\nGE*1*1~\nIEA*1*000000001~\n",
			[]at{{RuleEnvelopeMissingID, "ST", 3}}},
		{"empty ST02 with non-empty SE02",
			head + gsLine("1") + "ST*835*~\nSE*2*0001~\nGE*1*1~\nIEA*1*000000001~\n",
			[]at{{RuleEnvelopeMissingID, "ST", 3}, {RuleControlNumber, "SE", 4}}},
		{"two empty ST02 in one group",
			head + gsLine("1") + "ST*835*~\nSE*2*~\nST*835*~\nSE*2*~\nGE*2*1~\nIEA*1*000000001~\n",
			[]at{{RuleEnvelopeMissingID, "ST", 3}, {RuleEnvelopeMissingID, "ST", 5}}},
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
				if rep.Format != FormatX12 {
					t.Fatalf("%s: format = %s, want %s", api, rep.Format, FormatX12)
				}
				var got []at
				for _, f := range rep.Findings {
					got = append(got, at{f.Rule, f.Record, f.Line})
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s: findings %v, want %v", api, got, tc.want)
				}
				for _, f := range rep.Findings {
					if f.Rule == RuleEnvelopeMissingID && f.Severity != SeverityError {
						t.Errorf("%s: %s severity = %s, want error", api, f.Rule, f.Severity)
					}
				}
			}
			if f := firstOf(mem, RuleEnvelopeMissingID); f != nil {
				want := "ST02 transaction set control number is empty"
				if f.Record == "GS" {
					want = "GS06 group control number is empty"
				}
				if f.Message != want {
					t.Errorf("message = %q, want %q", f.Message, want)
				}
			}
			compareStreamReport(t, data, Options{}, streamed)
		})
	}
}

func TestControlNumberScopesDoNotCollide(t *testing.T) {
	// Generators routinely reuse the same number for ISA13, GS06 and ST02.
	// Those live in different scopes and must not be reported as duplicates.
	input := "ISA*00*          *00*          *ZZ*NORTHGATEHEALTH*ZZ*VALEMEDGROUP   " +
		"*260115*1430*^*00501*000000001*0*P*:~\n" +
		"GS*HP*A*B*20260115*1430*000000001*X*005010X221A1~\n" +
		"ST*835*000000001~\nBPR*I*100.00*C*ACH*CCP~\nSE*3*000000001~\n" +
		"GE*1*000000001~\nIEA*1*000000001~\n"

	rep := Lint("test", []byte(input), Options{})
	requireRule(t, rep, RuleDupControl, 0)
}

func TestGS06ResetsPerInterchange(t *testing.T) {
	// The same GS06 in two different interchanges is legitimate.
	body := func(isaCtl string) string {
		return "ISA*00*          *00*          *ZZ*NORTHGATEHEALTH*ZZ*VALEMEDGROUP   " +
			"*260115*1430*^*00501*" + isaCtl + "*0*P*:~\n" +
			"GS*HP*A*B*20260115*1430*1*X*005010X221A1~\n" +
			"ST*835*0001~\nSE*2*0001~\nGE*1*1~\nIEA*1*" + isaCtl + "~\n"
	}
	rep := Lint("test", []byte(body("000000001")+body("000000002")), Options{})
	requireRule(t, rep, RuleDupControl, 0)
}

// isaWithISA11 builds a 106-character ISA whose ISA11 and ISA12 are given, so
// the 4010 and 5010 readings of that element can be tested against each other.
func isaWithISA11(isa11 byte, version string) string {
	return "ISA*00*          *00*          *ZZ*NORTHGATEHEALTH*ZZ*VALEMEDGROUP   " +
		"*260115*1430*" + string(isa11) + "*" + version + "*000000001*0*P*:~"
}

func TestISA11DeclaresARepetitionSeparatorOnlyWhenNonAlphanumeric(t *testing.T) {
	tests := []struct {
		name    string
		isa11   byte
		version string
		want    byte
	}{
		{"5010 caret is a separator", '^', "00501", '^'},
		{"5010 pipe is a separator", '|', "00501", '|'},
		{"4010 U declares no separator", 'U', "00401", 0},
		{"alphanumeric under 5010 still declares none", 'U', "00501", 0},
		{"a digit declares none", '7', "00501", 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(isaWithISA11(tc.isa11, tc.version) + "\nIEA*0*000000001~\n")
			d, ok := deriveDelims(body, 0)
			if !ok {
				t.Fatal("expected separators to be derivable")
			}
			if d.Repetition != tc.want {
				t.Errorf("repetition separator = %q, want %q", d.Repetition, tc.want)
			}
			if d.ISALen != 106 {
				t.Errorf("ISA length = %d, want 106", d.ISALen)
			}
		})
	}
}

func TestCaretIsEvaluatedUnlessDeclared(t *testing.T) {
	// The caret is outside both X12 character sets, so it is only exempt from the
	// character rules when ISA11 declares it as the repetition separator.
	body := func(isa11 byte, version string) []byte {
		return []byte(isaWithISA11(isa11, version) + "\n" +
			"GS*HP*A*B*20260115*1430*1*X*005010X221A1~\n" +
			"ST*835*0001~\nN1*PE*VALE^MEDICAL GROUP~\nSE*3*0001~\nGE*1*1~\n" +
			"IEA*1*000000001~\n")
	}

	t.Run("declared as the repetition separator, so structural", func(t *testing.T) {
		rep := Lint("test", body('^', "00501"), Options{})
		requireRule(t, rep, RuleX12Extended, 0)
	})

	t.Run("not declared, so evaluated as content", func(t *testing.T) {
		rep := Lint("test", body('U', "00401"), Options{})
		requireRule(t, rep, RuleX12Extended, 1)
		f := firstOf(rep, RuleX12Extended)
		if f.Actual != "^" {
			t.Errorf("actual = %q, want the caret", f.Actual)
		}
	})

	t.Run("a 4010 U is not reported as an alphanumeric separator", func(t *testing.T) {
		rep := Lint("test", body('U', "00401"), Options{})
		requireRule(t, rep, RuleX12Separator, 0)
	})

	t.Run("an undeclared U keeps its ordinary meaning in content", func(t *testing.T) {
		// With ISA11 treated as a separator, every "U" in the file would be
		// silently exempt from the character rules.
		src := newSource("test", body('U', "00401"), FormatX12, Options{}, &Report{})
		if structuralCharacters(src)['U'] {
			t.Error("U must not be treated as a structural character")
		}
	})
}

// An outer envelope segment closes a transaction set left open, so the ST that
// lost its SE is reported on its own line and a later SE cannot pair with it.
func TestX12OuterEnvelopeClosesOpenST(t *testing.T) {
	const (
		gs1 = "GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*1*X*005010X221A1~\n"
		gs2 = "GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*2*X*005010X221A1~\n"
		st  = "ST*835*0001~\nBPR*I*100.00*C*ACH*CCP~\n"
		se  = "SE*3*0001~\n"
	)
	isa1 := isa("000000001", "260115", "1430") + "\n"
	isa2 := isa("000000002", "260115", "1430") + "\n"
	type at struct {
		record string
		line   int
	}
	tests := []struct {
		name     string
		body     string
		unclosed []at
		seLine   int
	}{
		{"ISA", isa1 + gs1 + st + isa2 + gs1 + se + "GE*0*1~\nIEA*1*000000002~\n",
			[]at{{"ISA", 1}, {"GS", 2}, {"ST", 3}}, 7},
		{"IEA", isa1 + gs1 + st + "IEA*1*000000001~\n" + isa2 + gs1 + se + "GE*0*1~\nIEA*1*000000002~\n",
			[]at{{"GS", 2}, {"ST", 3}}, 8},
		{"GS", isa1 + gs1 + st + gs2 + se + "GE*0*2~\nIEA*2*000000001~\n",
			[]at{{"GS", 2}, {"ST", 3}}, 6},
		// A stray ST between interchanges is closed by the next ISA, not left
		// for an SE that arrives before any GS.
		{"ISA after stray ST", isa1 + gs1 + "GE*0*1~\nIEA*1*000000001~\n" + st + isa2 + se +
			"IEA*0*000000002~\n",
			[]at{{"ST", 5}}, 8},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			rep := Lint("test", data, Options{})
			var got []at
			for _, f := range rep.Findings {
				if f.Rule == RuleUnclosed {
					got = append(got, at{f.Record, f.Line})
				}
			}
			if !reflect.DeepEqual(got, tc.unclosed) {
				t.Errorf("%s findings at %v, want %v", RuleUnclosed, got, tc.unclosed)
			}
			// The SE is unopened and nothing else: it is not compared with
			// the ST that the outer segment already closed.
			var onSE []string
			for _, f := range rep.Findings {
				if f.Line == tc.seLine {
					onSE = append(onSE, f.Rule)
				}
			}
			if !reflect.DeepEqual(onSE, []string{RuleUnopened}) {
				t.Errorf("findings on the SE line = %v, want [%s]", onSE, RuleUnopened)
			}
			streamed, err := LintReader("stream", bytes.NewReader(data), Options{})
			if err != nil {
				t.Fatalf("LintReader: %v", err)
			}
			compareStreamReport(t, data, Options{}, streamed)
		})
	}
}

// An ISA closes a functional group left open between interchanges, so a later
// GE is reported as unopened rather than paired with a GS from before the ISA.
func TestX12ISAClosesStrayGS(t *testing.T) {
	const (
		gs1 = "GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*1*X*005010X221A1~\n"
		gs2 = "GS*HP*NORTHGATEHEALTH*VALEMEDGROUP*20260115*1430*2*X*005010X221A1~\n"
		st  = "ST*835*0001~\nBPR*I*100.00*C*ACH*CCP~\n"
		se  = "SE*3*0001~\n"
	)
	first := isa("000000001", "260115", "1430") + "\n" + gs1 + "GE*0*1~\nIEA*1*000000001~\n"
	isa2 := isa("000000002", "260115", "1430") + "\n"
	type at struct {
		record string
		line   int
	}
	tests := []struct {
		name     string
		body     string
		unclosed []at
		stLine   int // the second interchange's ST, outside any GS
		geLine   int
	}{
		{"stray GS", first + gs2 + isa2 + st + se + "GE*1*2~\nIEA*0*000000002~\n",
			[]at{{"GS", 5}}, 7, 10},
		{"stray GS with an open ST", first + gs2 + st + isa2 + st + se + "GE*1*2~\nIEA*0*000000002~\n",
			[]at{{"GS", 5}, {"ST", 6}}, 9, 12},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			rep := Lint("test", data, Options{})
			var got []at
			for _, f := range rep.Findings {
				if f.Rule == RuleUnclosed {
					got = append(got, at{f.Record, f.Line})
				}
			}
			if !reflect.DeepEqual(got, tc.unclosed) {
				t.Errorf("%s findings at %v, want %v", RuleUnclosed, got, tc.unclosed)
			}
			var onST, onGE []string
			for _, f := range rep.Findings {
				switch f.Line {
				case tc.stLine:
					onST = append(onST, f.Rule)
				case tc.geLine:
					onGE = append(onGE, f.Rule)
				}
			}
			if !reflect.DeepEqual(onST, []string{RuleEnvelopeNesting}) {
				t.Errorf("findings on the second ST line = %v, want [%s]", onST, RuleEnvelopeNesting)
			}
			if !reflect.DeepEqual(onGE, []string{RuleUnopened}) {
				t.Errorf("findings on the GE line = %v, want [%s]", onGE, RuleUnopened)
			}
			streamed, err := LintReader("stream", bytes.NewReader(data), Options{})
			if err != nil {
				t.Fatalf("LintReader: %v", err)
			}
			compareStreamReport(t, data, Options{}, streamed)
		})
	}
}
