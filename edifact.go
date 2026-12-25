package edilint

import (
	"fmt"
	"strconv"
	"strings"
)

// EDIFACT envelope checks: UNB/UNZ, UNG/UNE and UNH/UNT pairing, trailer
// recounts, control-reference matching, and the UNA service string advice.
// Envelope level only — message content is out of scope, exactly as the X12
// checks stop at the ST/SE boundary.

// edifactDelims holds the service characters in force for an EDIFACT
// interchange: the defaults of the standard's level A repertoire, or the ones
// a UNA service string advice declares.
type edifactDelims struct {
	Component byte // ":" unless UNA declares otherwise
	Element   byte // "+"
	Decimal   byte // "."
	Release   byte // "?"
	// Repetition is UNA position 7, a separator only under syntax version 4.
	// A space declares none, which is also how version 3 reserves the position.
	Repetition byte
	Segment    byte // "'"
	// Declared is false when the file could not be read as EDIFACT at all.
	Declared bool
	// UNA is true when the file carried a service string advice.
	UNA bool
}

func defaultEdifactDelims() edifactDelims {
	return edifactDelims{
		Component: ':', Element: '+', Decimal: '.', Release: '?', Segment: '\'',
		Declared: true,
	}
}

// unaLength is the fixed size of a service string advice: the three-letter tag
// and six service characters. UNA has no terminator; its ninth character is the
// terminator declaration itself.
const unaLength = 9

// buildEdifact derives the service characters and tokenizes the body into
// segments. Like buildX12, structural problems found here are reported rather
// than returned, so a malformed file still produces a report.
func (s *source) buildEdifact(rep *Report) {
	start := leadingSpace(s.Body)
	head := s.Body[start:]

	switch {
	case len(head) >= 3 && string(head[:3]) == "UNA":
		s.Edifact = defaultEdifactDelims()
		s.Edifact.UNA = true
		if len(head) < unaLength {
			rep.add(Finding{
				Rule:     RuleEdifactServiceString,
				Severity: SeverityError,
				Message: fmt.Sprintf("UNA service string advice is %d character(s); it is fixed at nine "+
					"(the tag and six service characters), so the declared separators are unusable and "+
					"the defaults were assumed", len(head)),
				Line: s.LineAt(start), Record: "UNA",
				Expected: "9", Actual: strconv.Itoa(len(head)),
			})
			start += len(head)
			break
		}
		s.Edifact.Component = head[3]
		s.Edifact.Element = head[4]
		s.Edifact.Decimal = head[5]
		s.Edifact.Release = head[6]
		if head[7] != ' ' {
			s.Edifact.Repetition = head[7]
		}
		s.Edifact.Segment = head[8]
		s.checkUNA(rep, s.LineAt(start))
		start += unaLength
	case len(head) >= 3 && string(head[:3]) == "UNB":
		s.Edifact = defaultEdifactDelims()
	default:
		// Format was forced to edifact but there is no envelope to read. Degrade
		// to lines so the character and terminator checks still run.
		rep.add(Finding{
			Rule:     RuleEdifactNesting,
			Severity: SeverityError,
			Message:  "no UNB segment found; file cannot be read as an EDIFACT interchange",
			Line:     1,
		})
		s.buildLines()
		s.assignIDs()
		return
	}

	s.FieldSep = s.Edifact.Element
	// A line break routinely follows the UNA; the first real segment starts on
	// content, exactly as the padding after every terminator is consumed below.
	for start < len(s.Body) && isPadByte(s.Body[start]) {
		start++
	}
	s.tokenizeEdifact(start)
	s.assignIDs()
}

// checkUNA validates the six declared service characters: mutually distinct,
// the separators not alphanumeric, and the decimal mark one of the two the
// standard allows. A colliding or alphanumeric set cannot be tokenized
// unambiguously, which is the same defect EL2005 reports for X12.
func (s *source) checkUNA(rep *Report, line int) {
	bad := func(msg string, actual byte) {
		rep.add(Finding{
			Rule:     RuleEdifactServiceString,
			Severity: SeverityError,
			Message:  msg,
			Line:     line, Record: "UNA",
			CodePoint: fmt.Sprintf("U+%04X", actual),
			Actual:    string(rune(actual)),
		})
	}

	named := []struct {
		name string
		b    byte
	}{
		{"component separator", s.Edifact.Component},
		{"element separator", s.Edifact.Element},
		{"release character", s.Edifact.Release},
		{"segment terminator", s.Edifact.Segment},
	}
	if s.Edifact.Repetition != 0 {
		named = append(named, struct {
			name string
			b    byte
		}{"repetition separator", s.Edifact.Repetition})
	}

	for _, n := range named {
		if isAlphanumericByte(n.b) {
			bad(fmt.Sprintf("UNA declares %q as the %s, an alphanumeric character; it cannot be "+
				"distinguished from data", string(rune(n.b)), n.name), n.b)
		}
	}
	if d := s.Edifact.Decimal; d != '.' && d != ',' {
		bad(fmt.Sprintf("UNA declares %q as the decimal mark; EDIFACT allows only a period or a comma",
			string(rune(d))), d)
	}

	withDecimal := append(named, struct {
		name string
		b    byte
	}{"decimal mark", s.Edifact.Decimal})
	for i := 0; i < len(withDecimal); i++ {
		for j := i + 1; j < len(withDecimal); j++ {
			if withDecimal[i].b != withDecimal[j].b {
				continue
			}
			bad(fmt.Sprintf("UNA declares the %s and the %s as the same character %q; the interchange "+
				"cannot be tokenized unambiguously", withDecimal[i].name, withDecimal[j].name,
				string(rune(withDecimal[i].b))), withDecimal[i].b)
		}
	}
}

// tokenizeEdifact splits the body on the segment terminator, honoring the
// release character, and records the inter-segment padding after each
// terminator the way the X12 tokenizer does.
func (s *source) tokenizeEdifact(start int) {
	body := s.Body
	term, release := s.Edifact.Segment, s.Edifact.Release
	pos, ordinal := start, 0
	for pos < len(body) {
		end := -1
		for i := pos; i < len(body); i++ {
			c := body[i]
			if c == release && i+1 < len(body) {
				i++
				continue
			}
			if c == term {
				end = i
				break
			}
		}
		if end < 0 {
			text := string(body[pos:])
			if strings.TrimSpace(text) != "" {
				ordinal++
				s.Records = append(s.Records, record{
					Text:    strings.TrimRight(text, "\r\n \t"),
					Offset:  pos,
					Line:    s.LineAt(pos),
					Ordinal: ordinal,
				})
			}
			return
		}
		ordinal++
		rec := record{
			Text:    string(body[pos:end]),
			Offset:  pos,
			Line:    s.LineAt(pos),
			Ordinal: ordinal,
			Term:    string(term),
		}
		p := end + 1
		for p < len(body) && body[p] != term && isPadByte(body[p]) {
			p++
		}
		rec.Pad = string(body[end+1 : p])
		s.Records = append(s.Records, rec)
		pos = p
	}
}

// edifactSplit splits a segment into its elements, honoring the release
// character. Released characters are kept as written — "?+" stays "?+" — so
// two references compare equal exactly when their raw spellings do.
func edifactSplit(text string, element, release byte) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == release && i+1 < len(text) {
			cur.WriteByte(c)
			i++
			cur.WriteByte(text[i])
			continue
		}
		if c == element {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	return append(out, cur.String())
}

// checkEdifactSegmentTerms reports segments that are not closed by the segment
// terminator in force, which in practice means a truncated file. Only the
// final segment can be unterminated, because tokenization splits on the
// terminator everywhere else.
func checkEdifactSegmentTerms(s *source, rep *Report) {
	for r := range s.records() {
		if r.Term != "" || strings.TrimSpace(r.Text) == "" {
			continue
		}
		rep.add(Finding{
			Rule:     RuleEdifactSegment,
			Severity: SeverityError,
			Message: fmt.Sprintf("segment %s is not closed by the segment terminator %q; "+
				"the interchange appears truncated", r.ID, string(rune(s.Edifact.Segment))),
			Line:         r.Line,
			RecordNumber: r.Ordinal,
			Record:       r.ID,
			Expected:     string(rune(s.Edifact.Segment)),
			Actual:       "end of file",
		})
	}
}

// reportEdifactMixed reports the record that first mixes ungrouped messages
// with functional groups at the top level of one interchange.
func reportEdifactMixed(rep *Report, r record, what string) {
	rep.add(Finding{
		Rule:     RuleEdifactNesting,
		Severity: SeverityError,
		Message: what + "; an interchange carries either messages or functional groups " +
			"at its top level, not both",
		Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
	})
}

// checkEdifactEnvelope verifies UNB/UNZ, UNG/UNE and UNH/UNT pairing, recounts
// the declared totals in every trailer, and matches header and trailer control
// references. Header references must also be unique within their scope.
func checkEdifactEnvelope(s *source, rep *Report) {
	if !s.Edifact.Declared {
		return
	}

	var unb, ung, unh envelopeLevel
	// UNZ-1 counts functional groups when the interchange uses them and
	// messages when it does not, so both are recounted.
	messages, groups := 0, 0
	trailingReported := false
	// An interchange carries either messages or functional groups at its top
	// level; the first record that mixes them is reported once.
	mixedReported := false
	// Each reference lives in its own scope: UNB-5 within the file, UNG-5
	// within its interchange, and UNH-1 within its group, or within its
	// interchange for ungrouped messages.
	seenUNB := newControlIndex() // file scope
	seenUNG := newControlIndex() // reset per interchange
	seenUNH := newControlIndex() // reset per interchange, for ungrouped messages

	for r := range s.records() {
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		if unh.open {
			unh.children++
		}
		f := s.Fields(r)

		switch r.ID {
		case "UNB":
			// Report the inner levels first, as UNZ does. A UNH or UNG left
			// open between interchanges is closed too, so a later UNT or UNE
			// cannot pair with it.
			if unh.open {
				reportEdifactUnclosed(rep, unh.rec, "UNH", "UNT")
				unh = envelopeLevel{}
			}
			if ung.open {
				reportEdifactUnclosed(rep, ung.rec, "UNG", "UNE")
				ung = envelopeLevel{}
			}
			if unb.open {
				reportEdifactUnclosed(rep, unb.rec, "UNB", "UNZ")
			}
			unb = envelopeLevel{open: true, rec: r, control: elem(f, 5)}
			seenUNG, seenUNH = newControlIndex(), newControlIndex()
			messages, groups = 0, 0
			trailingReported = false
			mixedReported = false
			if strings.TrimSpace(unb.control) == "" {
				rep.add(Finding{
					Rule:     RuleEdifactControlRef,
					Severity: SeverityError,
					Message:  "UNB-5 interchange control reference is empty",
					Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
				})
			}
			checkEdifactDuplicate(s, rep, r, "UNB-5", unb.control, seenUNB, "file")
			checkEdifactDateTime(s, rep, r, elem(f, 4))

		case "UNZ":
			if !unb.open {
				reportEdifactUnopened(rep, r, "UNZ", "UNB")
				continue
			}
			if unh.open {
				reportEdifactUnclosed(rep, unh.rec, "UNH", "UNT")
				unh = envelopeLevel{}
			}
			if ung.open {
				reportEdifactUnclosed(rep, ung.rec, "UNG", "UNE")
				ung = envelopeLevel{}
			}
			compareEdifactRef(rep, r, "UNB-5", unb.control, "UNZ-2", elem(f, 2))
			actual, unit := messages, "message(s) (UNH)"
			if groups > 0 {
				actual, unit = groups, "functional group(s) (UNG)"
			}
			compareEdifactCount(rep, r, RuleEdifactInterchangeCount, "UNZ-1", elem(f, 1), actual,
				unit, "the interchange")
			unb.open = false

		case "UNG":
			if !unb.open {
				rep.add(Finding{
					Rule:     RuleEdifactNesting,
					Severity: SeverityError,
					Message:  "UNG appears outside a UNB interchange",
					Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
				})
			}
			if unh.open {
				reportEdifactUnclosed(rep, unh.rec, "UNH", "UNT")
				unh = envelopeLevel{}
			}
			if ung.open {
				reportEdifactUnclosed(rep, ung.rec, "UNG", "UNE")
			}
			if unb.open && !mixedReported && groups == 0 && messages > 0 {
				reportEdifactMixed(rep, r, "UNG follows a message outside any functional group")
				mixedReported = true
			}
			groups++
			ung = envelopeLevel{open: true, rec: r, control: elem(f, 5), seen: newControlIndex()}
			if strings.TrimSpace(ung.control) == "" {
				rep.add(Finding{
					Rule:     RuleEdifactControlRef,
					Severity: SeverityError,
					Message:  "UNG-5 group reference number is empty",
					Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
				})
			}
			if unb.open {
				checkEdifactDuplicate(s, rep, r, "UNG-5", ung.control, seenUNG, "interchange")
			}

		case "UNE":
			if !ung.open {
				reportEdifactUnopened(rep, r, "UNE", "UNG")
				continue
			}
			if unh.open {
				reportEdifactUnclosed(rep, unh.rec, "UNH", "UNT")
				unh = envelopeLevel{}
			}
			compareEdifactRef(rep, r, "UNG-5", ung.control, "UNE-2", elem(f, 2))
			compareEdifactCount(rep, r, RuleEdifactGroupCount, "UNE-1", elem(f, 1), ung.children,
				"message(s) (UNH)", "the group")
			ung.open = false

		case "UNH":
			if !unb.open {
				rep.add(Finding{
					Rule:     RuleEdifactNesting,
					Severity: SeverityError,
					Message:  "UNH appears outside a UNB interchange",
					Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
				})
			}
			if unh.open {
				reportEdifactUnclosed(rep, unh.rec, "UNH", "UNT")
			}
			if unb.open && !mixedReported && groups > 0 && !ung.open {
				reportEdifactMixed(rep, r, "UNH appears outside a functional group in an interchange that uses UNG")
				mixedReported = true
			}
			messages++
			if ung.open {
				ung.children++
			}
			unh = envelopeLevel{open: true, rec: r, control: elem(f, 1), children: 1}
			if strings.TrimSpace(unh.control) == "" {
				rep.add(Finding{
					Rule:     RuleEdifactControlRef,
					Severity: SeverityError,
					Message:  "UNH-1 message reference number is empty",
					Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
				})
			}
			switch {
			case ung.open:
				checkEdifactDuplicate(s, rep, r, "UNH-1", unh.control, ung.seen, "functional group")
			case unb.open:
				checkEdifactDuplicate(s, rep, r, "UNH-1", unh.control, seenUNH, "interchange")
			}

		case "UNT":
			if !unh.open {
				reportEdifactUnopened(rep, r, "UNT", "UNH")
				continue
			}
			compareEdifactRef(rep, r, "UNH-1", unh.control, "UNT-2", elem(f, 2))
			compareEdifactCount(rep, r, RuleEdifactSegmentCount, "UNT-1", elem(f, 1), unh.children,
				"segment(s) from UNH through UNT inclusive", "the message")
			unh.open = false

		case "UNA":
			rep.add(Finding{
				Rule:     RuleEdifactServiceString,
				Severity: SeverityError,
				Message: "UNA service string advice appears after the interchange has started; " +
					"it is only honored as the very first thing in the file",
				Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
			})

		default:
			if !unb.open && !trailingReported {
				rep.add(Finding{
					Rule:     RuleEdifactTrailing,
					Severity: SeverityError,
					Message: fmt.Sprintf("segment %s appears outside any interchange; "+
						"data after UNZ is not part of a valid EDIFACT file", r.ID),
					Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
				})
				trailingReported = true
			}
		}
	}

	if unh.open {
		reportEdifactUnclosed(rep, unh.rec, "UNH", "UNT")
	}
	if ung.open {
		reportEdifactUnclosed(rep, ung.rec, "UNG", "UNE")
	}
	if unb.open {
		reportEdifactUnclosed(rep, unb.rec, "UNB", "UNZ")
	}
}

// checkEdifactDuplicate records a header control reference and reports a
// repeat within its scope on the repeating header.
func checkEdifactDuplicate(s *source, rep *Report, r record, element, value string, seen *controlIndex, scope string) {
	value = strings.TrimSpace(value)
	if value == "" || seen == nil {
		return
	}
	if prev, ok := seen.values[value]; ok {
		rep.add(Finding{
			Rule:     RuleEdifactDupReference,
			Severity: SeverityError,
			Message: fmt.Sprintf("%s control reference %q is already used by record %d in this %s; "+
				"control references must be unique within their scope", element, value, prev, scope),
			Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
			Expected: fmt.Sprintf("unique %s within the %s", element, scope),
			Actual:   value,
		})
		return
	}
	if !s.acceptState(len(seen.values)+1, seen.bytes+len(value)) {
		return
	}
	seen.bytes += len(value)
	seen.values[strings.Clone(value)] = r.Ordinal
}

// compareEdifactRef matches a trailer control reference against its header,
// with the same string-first, numerically-equal-is-a-warning grading the X12
// control-number check uses.
func compareEdifactRef(rep *Report, r record, headerName, headerVal, trailerName, trailerVal string) {
	h, t := strings.TrimSpace(headerVal), strings.TrimSpace(trailerVal)
	if h == t {
		return
	}
	hn, herr := strconv.Atoi(h)
	tn, terr := strconv.Atoi(t)
	if herr == nil && terr == nil && hn == tn {
		rep.add(Finding{
			Rule:     RuleEdifactControlRef,
			Severity: SeverityWarning,
			Message: fmt.Sprintf("%s is %q but %s is %q; the values are numerically equal but not identical, "+
				"and strict partners compare them as strings", headerName, h, trailerName, t),
			Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
			Expected: h, Actual: t,
		})
		return
	}
	rep.add(Finding{
		Rule:     RuleEdifactControlRef,
		Severity: SeverityError,
		Message: fmt.Sprintf("%s is %q but the matching %s is %q; header and trailer control references must match",
			headerName, h, trailerName, t),
		Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
		Expected: h, Actual: t,
	})
}

// compareEdifactCount recounts a declared trailer total against what the
// enclosing envelope contains. The count elements are mandatory in EDIFACT, so
// an empty value is an error here, unlike the optional HL7v2 batch counts.
func compareEdifactCount(rep *Report, r record, rule, element, declared string, actual int, unit, scope string) {
	d := strings.TrimSpace(declared)
	n, err := strconv.Atoi(d)
	if d == "" || err != nil {
		rep.add(Finding{
			Rule:     rule,
			Severity: SeverityError,
			Message:  fmt.Sprintf("%s is %q, which is not a number; the declared count cannot be verified", element, declared),
			Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
			Expected: "an integer", Actual: declared,
		})
		return
	}
	if n == actual {
		return
	}
	rep.add(Finding{
		Rule:     rule,
		Severity: SeverityError,
		Message: fmt.Sprintf("%s declares %d %s but %s contains %d",
			element, n, unit, scope, actual),
		Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
		Expected: strconv.Itoa(n), Actual: strconv.Itoa(actual),
	})
}

// checkEdifactDateTime validates the UNB-4 date and time of preparation
// (S004): a YYMMDD or CCYYMMDD calendar date, then an HHMM time. An empty
// element or component is left alone; presence is a different question.
func checkEdifactDateTime(s *source, rep *Report, r record, value string) {
	parts := strings.Split(value, string(s.Edifact.Component))
	date := strings.TrimSpace(parts[0])
	time := ""
	if len(parts) > 1 {
		time = strings.TrimSpace(parts[1])
	}
	bad := func(element, v, shape, reason string) {
		rep.add(Finding{
			Rule:     RuleEdifactDateTime,
			Severity: SeverityError,
			Message:  fmt.Sprintf("%s is %q: %s (expected %s)", element, v, reason, shape),
			Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
			Expected: shape, Actual: v,
		})
	}
	if reason := edifactDateProblem(date); reason != "" {
		bad("UNB-4 date (0017)", date, "YYMMDD or CCYYMMDD", reason)
	}
	if reason := edifactTimeProblem(time); reason != "" {
		bad("UNB-4 time (0019)", time, "HHMM", reason)
	}
}

// edifactDateProblem explains why a YYMMDD or CCYYMMDD date is not a real
// calendar date, or returns "" when it is one or is empty.
func edifactDateProblem(v string) string {
	if v == "" {
		return ""
	}
	if !allDigits(v) {
		return "contains non-digit characters"
	}
	if len(v) != 6 && len(v) != 8 {
		return fmt.Sprintf("expected 6 or 8 digits, got %d", len(v))
	}
	var year int
	if len(v) == 8 {
		year, _ = strconv.Atoi(v[0:4])
		v = v[4:]
	} else {
		// As for X12 YYMMDD, 00-69 fall in the 2000s; the century only
		// matters for the February leap-day check.
		yy, _ := strconv.Atoi(v[0:2])
		if yy <= 69 {
			year = 2000 + yy
		} else {
			year = 1900 + yy
		}
		v = v[2:]
	}
	month, _ := strconv.Atoi(v[0:2])
	day, _ := strconv.Atoi(v[2:4])
	if month < 1 || month > 12 {
		return fmt.Sprintf("month %02d is out of range", month)
	}
	if maxDay := daysInMonth(year, month); day < 1 || day > maxDay {
		return fmt.Sprintf("day %02d is out of range for month %02d (max %d)", day, month, maxDay)
	}
	return ""
}

// edifactTimeProblem explains why an HHMM time is not a real time of day, or
// returns "" when it is one or is empty.
func edifactTimeProblem(v string) string {
	if v == "" {
		return ""
	}
	if !allDigits(v) {
		return "contains non-digit characters"
	}
	if len(v) != 4 {
		return fmt.Sprintf("expected 4 digits, got %d", len(v))
	}
	hour, _ := strconv.Atoi(v[0:2])
	minute, _ := strconv.Atoi(v[2:4])
	if hour > 23 {
		return fmt.Sprintf("hour %02d is out of range", hour)
	}
	if minute > 59 {
		return fmt.Sprintf("minute %02d is out of range", minute)
	}
	return ""
}

func reportEdifactUnclosed(rep *Report, r record, header, trailer string) {
	rep.add(Finding{
		Rule:     RuleEdifactUnclosed,
		Severity: SeverityError,
		Message:  fmt.Sprintf("%s is never closed by a matching %s", header, trailer),
		Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
		Expected: trailer, Actual: "none",
	})
}

func reportEdifactUnopened(rep *Report, r record, trailer, header string) {
	rep.add(Finding{
		Rule:     RuleEdifactUnopened,
		Severity: SeverityError,
		Message:  fmt.Sprintf("%s appears without a preceding %s", trailer, header),
		Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
		Expected: header, Actual: "none",
	})
}
