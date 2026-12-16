package edilint

import (
	"fmt"
	"strconv"
	"strings"
)

// HL7v2 batch structure checks: FHS/FTS and BHS/BTS pairing, the declared
// batch and message counts, control IDs unique within their batch or file, and
// separator declarations that agree across every header in the file. Envelope
// level only — message content is out of scope, exactly as the X12 checks stop
// at the ST/SE boundary.
//
// A file of bare MSH messages is valid without any envelope, so the pairing
// checks run only when the file uses batch segments at all. The separator
// checks always run: a single message with malformed encoding characters is
// broken on its own.

// checkHL7Batch verifies the batch envelope of an HL7v2 input.
func checkHL7Batch(s *source, rep *Report) {
	checkHL7HeaderSeparators(s, rep)

	hasBatch := false
	for r := range s.records() {
		switch r.ID {
		case "FHS", "BHS", "BTS", "FTS":
			hasBatch = true
		}
	}
	if !hasBatch {
		return
	}

	var fhs, bhs envelopeLevel
	batches := 0
	strayReported := false
	// BHS-11 is unique within its file, or within the whole input when there
	// is no FHS; MSH-10 is unique within its batch. Messages outside a batch
	// have no scope and are not checked.
	batchIDs := newControlIndex()
	var messageIDs *controlIndex

	for r := range s.records() {
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		f := s.Fields(r)

		switch r.ID {
		case "FHS":
			// A new file closes a batch left open in the previous one, so
			// the next file's messages are not counted into it.
			if bhs.open {
				reportBatchUnclosed(rep, bhs.rec, "BHS", "BTS")
				bhs = envelopeLevel{}
				messageIDs = nil
			}
			if fhs.open {
				reportBatchUnclosed(rep, fhs.rec, "FHS", "FTS")
			}
			fhs = envelopeLevel{open: true, rec: r}
			batches = 0
			batchIDs = newControlIndex()

		case "FTS":
			if !fhs.open {
				reportBatchUnopened(rep, r, "FTS", "FHS")
				continue
			}
			if bhs.open {
				reportBatchUnclosed(rep, bhs.rec, "BHS", "BTS")
				bhs = envelopeLevel{}
			}
			compareBatchCount(rep, r, RuleBatchFileCount, "FTS-1", elem(f, 1), batches,
				"batch(es) (BHS)", "the file")
			fhs.open = false

		case "BHS":
			if bhs.open {
				reportBatchUnclosed(rep, bhs.rec, "BHS", "BTS")
			}
			batches++
			bhs = envelopeLevel{open: true, rec: r}
			id := hl7HeaderValue(r, 11)
			checkBatchMissing(rep, r, "BHS-11", id, "batch")
			checkBatchDuplicate(s, rep, r, "BHS-11", id, batchIDs, "file")
			messageIDs = newControlIndex()

		case "BTS":
			if !bhs.open {
				reportBatchUnopened(rep, r, "BTS", "BHS")
				continue
			}
			compareBatchCount(rep, r, RuleBatchMessageCount, "BTS-1", elem(f, 1), bhs.children,
				"message(s) (MSH)", "the batch")
			bhs.open = false
			messageIDs = nil

		case "MSH":
			if bhs.open {
				bhs.children++
				id := hl7HeaderValue(r, 10)
				checkBatchMissing(rep, r, "MSH-10", id, "message")
				checkBatchDuplicate(s, rep, r, "MSH-10", id, messageIDs, "batch")
			} else if !strayReported {
				rep.add(Finding{
					Rule:     RuleBatchStrayMessage,
					Severity: SeverityWarning,
					Message: "MSH appears outside any batch in a file that uses batch envelopes; " +
						"batch-aware readers process only the messages between BHS and BTS",
					Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
				})
				strayReported = true
			}
		}
	}

	if bhs.open {
		reportBatchUnclosed(rep, bhs.rec, "BHS", "BTS")
	}
	if fhs.open {
		reportBatchUnclosed(rep, fhs.rec, "FHS", "FTS")
	}
}

// checkBatchDuplicate records a batch or message control ID and reports a
// repeat within its scope. An acknowledgment names the message it answers by
// MSH-10 (MSA-2), so a repeat makes the batch's acknowledgments ambiguous.
func checkBatchDuplicate(s *source, rep *Report, r record, element, value string, seen *controlIndex, scope string) {
	value = strings.TrimSpace(value)
	if value == "" || seen == nil {
		return
	}
	if prev, ok := seen.values[value]; ok {
		rep.add(Finding{
			Rule:     RuleBatchDuplicateControlID,
			Severity: SeverityWarning,
			Message: fmt.Sprintf("%s control ID %q is already used by record %d in this %s; "+
				"acknowledgments name what they answer by control ID, so it must be unique within its scope",
				element, value, prev, scope),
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

// checkBatchMissing reports an empty batch or message control ID. A header
// too short to carry the field counts as empty. An acknowledgment names what
// it answers by control ID, so an empty one cannot be acknowledged on its own.
func checkBatchMissing(rep *Report, r record, element, value, unit string) {
	if strings.TrimSpace(value) != "" {
		return
	}
	rep.add(Finding{
		Rule:     RuleBatchMissingControlID,
		Severity: SeverityWarning,
		Message: fmt.Sprintf("%s control ID is empty; acknowledgments name what they answer by control ID, "+
			"so this %s cannot be acknowledged individually", element, unit),
		Line: r.Line, RecordNumber: r.Ordinal, Record: r.ID,
		Expected: "a non-empty " + element, Actual: value,
	})
}

// hl7HeaderValue returns field n of an FHS, BHS or MSH, read with the
// header's own field separator. The separator is field 1, so field n is the
// (n-1)th piece of the text split on it. It walks the separators instead of
// splitting so that reading a header field does not allocate.
func hl7HeaderValue(r record, n int) string {
	if len(r.Text) < 4 {
		return ""
	}
	sep, rest := r.Text[3:4], r.Text
	for i := 1; i < n; i++ {
		j := strings.Index(rest, sep)
		if j < 0 {
			return ""
		}
		rest = rest[j+1:]
	}
	if j := strings.Index(rest, sep); j >= 0 {
		return rest[:j]
	}
	return rest
}

// hl7Header is one FHS, BHS or MSH with its declared separators: the field
// separator is the byte after the tag, and the first field after that holds
// the encoding characters.
type hl7Header struct {
	rec      record
	sep      byte
	encoding string
}

// checkHL7HeaderSeparators validates each header's encoding characters and
// reports headers that disagree with the file's first one. Batch tooling reads
// every message with the separators of the header it saw first, so a message
// that declares different ones is misparsed, not honored.
func checkHL7HeaderSeparators(s *source, rep *Report) {
	var first hl7Header
	found := false
	for r := range s.records() {
		h, ok := parseHL7Header(r)
		if !ok {
			continue
		}
		checkHL7Encoding(rep, h)
		if !found {
			first, found = h, true
		}
	}
	if !found {
		return
	}
	for r := range s.records() {
		h, ok := parseHL7Header(r)
		if !ok || h.rec.Ordinal == first.rec.Ordinal {
			continue
		}
		if h.sep != first.sep {
			rep.add(Finding{
				Rule:     RuleBatchSeparator,
				Severity: SeverityError,
				Message: fmt.Sprintf("%s declares field separator %q but the file's first header (%s on line %d) "+
					"declares %q; every header in a file must use the same separators",
					h.rec.ID, string(rune(h.sep)), first.rec.ID, first.rec.Line, string(rune(first.sep))),
				Line: h.rec.Line, RecordNumber: h.rec.Ordinal, Record: h.rec.ID,
				Expected: string(rune(first.sep)), Actual: string(rune(h.sep)),
			})
		}
		if h.encoding != first.encoding {
			rep.add(Finding{
				Rule:     RuleBatchSeparator,
				Severity: SeverityError,
				Message: fmt.Sprintf("%s-2 is %q but the file's first header (%s on line %d) declares %q; "+
					"every header in a file must use the same encoding characters",
					h.rec.ID, h.encoding, first.rec.ID, first.rec.Line, first.encoding),
				Line: h.rec.Line, RecordNumber: h.rec.Ordinal, Record: h.rec.ID,
				Expected: first.encoding, Actual: h.encoding,
			})
		}
	}
}

func parseHL7Header(r record) (hl7Header, bool) {
	if len(r.Text) < 4 || (r.ID != "FHS" && r.ID != "BHS" && r.ID != "MSH") {
		return hl7Header{}, false
	}
	sep, rest := r.Text[3], r.Text[4:]
	if i := strings.IndexByte(rest, sep); i >= 0 {
		rest = rest[:i]
	}
	return hl7Header{rec: r, sep: sep, encoding: rest}, true
}

// checkHL7Encoding validates one header's encoding characters: four of them
// (component, repetition, escape, subcomponent), or five when the truncation
// character of v2.7 is declared, none a letter or digit, all distinct and
// none equal to the field separator.
func checkHL7Encoding(rep *Report, h hl7Header) {
	element := h.rec.ID + "-2"
	bad := func(reason string) {
		rep.add(Finding{
			Rule:     RuleBatchSeparator,
			Severity: SeverityError,
			Message: fmt.Sprintf("%s is %q: %s (expected four or five distinct encoding characters, "+
				"conventionally %q)", element, h.encoding, reason, `^~\&`),
			Line: h.rec.Line, RecordNumber: h.rec.Ordinal, Record: h.rec.ID,
			Expected: `^~\&`, Actual: h.encoding,
		})
	}

	switch len(h.encoding) {
	case 4, 5:
	case 0:
		bad("empty encoding characters")
		return
	default:
		bad(fmt.Sprintf("expected 4 or 5 characters, got %d", len(h.encoding)))
		return
	}

	for i := 0; i < len(h.encoding); i++ {
		if c := h.encoding[i]; isAlphanumericByte(c) {
			bad(fmt.Sprintf("encoding character %q is a letter or digit", string(rune(c))))
			return
		}
	}

	seen := map[byte]bool{}
	for i := 0; i < len(h.encoding); i++ {
		c := h.encoding[i]
		if c == h.sep {
			bad(fmt.Sprintf("character %d repeats the field separator %q", i+1, string(rune(h.sep))))
			return
		}
		if seen[c] {
			bad(fmt.Sprintf("character %q appears twice", string(rune(c))))
			return
		}
		seen[c] = true
	}
}

// compareBatchCount recounts a declared batch or message total. The HL7v2
// count fields are optional, so an empty value verifies nothing rather than
// failing; that is the difference from the mandatory X12 and EDIFACT counts.
func compareBatchCount(rep *Report, r record, rule, element, declared string, actual int, unit, scope string) {
	d := strings.TrimSpace(declared)
	if d == "" {
		return
	}
	n, err := strconv.Atoi(d)
	if err != nil {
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

func reportBatchUnclosed(rep *Report, r record, header, trailer string) {
	rep.add(Finding{
		Rule:     RuleBatchUnclosed,
		Severity: SeverityError,
		Message:  fmt.Sprintf("%s is never closed by a matching %s", header, trailer),
		Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
		Expected: trailer, Actual: "none",
	})
}

func reportBatchUnopened(rep *Report, r record, trailer, header string) {
	rep.add(Finding{
		Rule:     RuleBatchUnopened,
		Severity: SeverityError,
		Message:  fmt.Sprintf("%s appears without a preceding %s", trailer, header),
		Line:     r.Line, RecordNumber: r.Ordinal, Record: r.ID,
		Expected: header, Actual: "none",
	})
}
