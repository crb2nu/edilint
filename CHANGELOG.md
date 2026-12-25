# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
this project will follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html)
from its first tag.

## [Unreleased]

### Fixed

- `edilint fix` no longer rewrites an SE01 or BTS-1 that lint reports as
  unopened: the recount walkers now close an open ST at ISA, IEA and GS, and
  an open BHS at FHS, as the lint walkers do (`fix.go`).
- An `ISA` now closes a `GS` left open between interchanges, and a `UNB` closes
  a `UNH` or `UNG` left open between interchanges, inner level first, so a later
  `GE`, `UNT` or `UNE` is reported as unopened instead of being compared with a
  header from another interchange (`x12.go`, `edifact.go`).

## [0.9.0] - 2026-12-24

### Added

- A test fails the build if the `edilint` command links `net`, any `net/...`
  package or `crypto/tls`, enforcing the v1.0 "zero network" promise
  (`cmd/edilint/imports_test.go`).
- `EL7011` (`edifact.datetime`, error) reports a UNB-4 date of preparation
  that is not a real `YYMMDD` or `CCYYMMDD` date, or a time of preparation
  that is not a real `HHMM` time, the EDIFACT counterpart of `EL3010`. An
  empty date or time is not reported. Its CONTRL reference is `UCI.0085` code
  `12`, invalid value (`edifact.go`, `rules.go`, `acks.go`).

### Fixed

- An outer envelope segment now closes a transaction set or message left
  open: X12 `ISA`, `IEA` and `GS` report an open `ST` as never closed by a
  matching `SE`, and EDIFACT `UNG` does the same for an open `UNH`. The
  finding sits on the header's own line, and a later `SE` or `UNT` is reported
  as unopened instead of being compared with a header from another group or
  interchange (`x12.go`, `edifact.go`).

## [0.8.0] - 2026-12-16

### Added

- `EL6007` (`hl7batch.duplicate-control-id`, warning) reports an MSH-10
  message control ID repeated within one batch, or a BHS-11 batch control ID
  repeated within one file (or the whole input when there is no FHS). The
  finding sits on the repeating header and names the first record. Empty IDs,
  messages outside any batch and files with no batch envelope are not checked.
  State is bounded by `StreamLimits` (`hl7batch.go`, `rules.go`, `finding.go`).
- `EL6008` (`hl7batch.missing-control-id`, warning) reports an empty MSH-10
  on a message inside a batch, or an empty BHS-11, since an acknowledgment
  cannot name a message or batch without one. A header too short to carry the
  field counts as empty. Messages outside any batch, files with no batch
  envelope and FHS-11 are not checked (`hl7batch.go`, `rules.go`,
  `finding.go`).
- `edilint gen` and `Generate` inject `EL6007` (hl7v2: the second MSH-10
  repeats the first) and `EL7010` (edifact: the second UNH-1 and UNT-2 repeat
  the first reference). Both need at least 2 messages and are refused before
  writing otherwise. Each still yields exactly one finding; EL6007 is a warning
  (`generate.go`, `cmd/edilint/gen.go`, `README.md`).

### Fixed

- `edilint gen`, `Generate`, the HL7 test fixtures and the rule-page examples
  wrote the file and batch control IDs in FHS-10 and BHS-10; they now go in
  FHS-11 and BHS-11, and the file header comment moves from FHS-9 to FHS-10
  (`generate.go`, `internal/rulesdoc/examples.go`, `testdata/`).
- An X12 `ST` that follows its group's `GE` now gets only the "ST appears
  outside a GS functional group" finding. It is no longer checked against the
  closed group's ST02 control numbers (a false `EL3009`) and no longer counts
  toward that group's transaction sets (`x12.go`, `x12_test.go`).
- An HL7v2 `FHS` that arrives while a batch is still open now closes that
  batch and reports it as `EL6001` (`hl7batch.unclosed`), just as the end of
  input does. Messages and a `BTS` from the next file are no longer counted into
  the old batch, which used to hide the stray message and check `BTS-1` against
  messages from both files (`hl7batch.go`, `hl7batch_test.go`).
- HL7v2 encoding characters (`MSH-2`, `FHS-2`, `BHS-2`) that include a
  letter or digit are now reported as `EL6005` (`hl7batch.separator`), as X12
  and EDIFACT delimiters already are. A header such as `MSH|A~\&|` used to
  pass, although a letter as the component separator splits ordinary data
  (`hl7batch.go`, `hl7batch_test.go`).

### Security

- CI and release builds use Go 1.26.12 (`.go-version`, the `.go-base` image,
  the GitHub workflows through `go-version-file`). govulncheck reports
  GO-2026-7037, GO-2026-7049, GO-2026-7051 and GO-2026-7052 (`net/http`) and
  GO-2026-7039 (`mime/multipart`) under 1.26.11; `net/http` symbols are
  reachable from `Generate` and from the release check. The Go 1.23
  compatibility job is unchanged.

## [0.7.0] - 2026-12-01

### Added

- `EL7010` (`edifact.duplicate-control-reference`) reports a repeated EDIFACT
  control reference within its scope: UNB-5 within the file, UNG-5 within its
  interchange, and UNH-1 within its functional group, or within its interchange
  when no groups are used. The finding is on the repeating header, names the
  first record, and cites CONTRL `UCI.0085`, `UCF.0085` and `UCM.0085` code 26.
  Empty references stay with `EL7006`.

### Changed

- `EL3011` (`envelope.missing-control-id`) also reports an empty or
  whitespace-only GS06 group control number and ST02 transaction set control
  number, on the GS or ST record. A blank header closed by a blank trailer
  previously linted clean. The TA1 018 acknowledgment mapping now applies only
  to an empty ISA13.
- `EL7008` (`edifact.nesting`) reports an EDIFACT interchange that mixes UNG
  functional groups with ungrouped UNH messages, once per interchange at the
  first record that creates the mix, and cites CONTRL `UCI.0085` code 30.
  `edilint fix` already withheld recounts for such interchanges; UNZ-1 counting
  is unchanged.
- The composite Action's `version` input no longer pins a release. Left
  empty, it installs the ref named in the `uses:` line (`github.action_ref`),
  so `uses: crb2nu/edilint@v0.7.0` installs v0.7.0 and release prep no longer
  edits `action.yml`. Under `uses: ./` the ref is empty, so `version` must be
  set; the Action exits 2 with an error naming the input otherwise. The
  `action-smoke` `released` job passes `version: ${{ github.ref_name }}`.
- The composite Action accepts `version: source` and builds edilint from the
  checkout it runs from (the repository under `uses: ./`, the pinned ref under
  `uses: crb2nu/edilint@<ref>`), without consulting the module proxy. The
  `action-smoke` workflow uses it on pushes and pull requests and proves the
  released default only on tag pushes and on demand, so the commit that bumps
  the default version no longer fails the smoke workflow before the tag exists.
- `make fuzz` retries a target once when the fuzzing engine reports `context
  deadline exceeded` without a failing input, which is what a starved CI
  runner produces at the `-fuzztime` boundary; a real crasher still fails
  the first time.
- The release builds with GoReleaser v2.20.3. With no zap stanza configured,
  the generated Homebrew cask now says `zap :not_required` instead of the
  `# No zap stanza required` comment v2.19.0 rendered, which Homebrew's
  `Cask/ZapNotRequired` cop rejects in `brew style`. v2.20.3 also escapes the
  snapshot version in generated Homebrew files (GHSA-qx28-5g8c-9fw6).

### Fixed

- EL7006 (`edifact.control-reference`) now reports an empty UNG-5 group
  reference and an empty UNH-1 message reference on the header segment, as
  it already did for UNB-5. Before this, an empty header reference closed by
  an equally empty UNE-2 or UNT-2 linted clean. An empty header with a
  non-empty trailer now gets both the empty finding and the mismatch.

### Security

- CI and release builds use Go 1.26.11 (`.go-version`, the `.go-base` image,
  the GitHub workflows through `go-version-file`). govulncheck reports
  GO-2026-6859 under 1.26.10 (`net/http` HTTP/1 server crash from a
  `MaxBytesReader` header race; `net/http` symbols are reachable from
  `Generate` through the writer flush path and from the release check). The
  Go 1.23 compatibility job is unchanged.

## [0.6.0] - 2026-11-04

### Added

- A composite GitHub Action at the repository root (`action.yml`), used as
  `uses: crb2nu/edilint@v0.6.0` with `files`, `format` (passed as `--output`,
  default `github`), optional `baseline` and `version` inputs and an
  `exit-code` output. `version` is the release tag of the binary the Action
  installs and defaults to `v0.6.0`, the release the Action ref names. The
  `action-smoke` workflow runs it on every push and pull request: green on
  `examples/remittance.x12`, red on `examples/shortcount.x12`.
- `TestREADMETranscriptsMatch` reads every `$ edilint …` example whose input
  lives under `examples/` straight from the README's `sh` blocks, runs it from
  the repository root and compares the transcript that follows, so a README
  transcript can no longer drift from the binary. It replaces
  `TestREADMEExamplesRun`; the `diff ours.x12 theirs.x12` example, whose
  inputs are illustrative, is skipped through a named allowlist.

### Changed

- README documents the Homebrew, release-archive and container install
  channels, and its `go install`, archive, container, GitHub Actions and
  pre-commit examples pin the current release (`v0.6.0`).
- GitLab CI refuses push pipelines on `mills-mq/` merge-train refs through a
  `workflow:` never-rule, so a Mills train ref runs only the queue's own
  `api`-source proof pipeline instead of a duplicate push pipeline.
- The release builds with GoReleaser v2.19.0 and the Homebrew cask's
  quarantine hook is declared as `hooks.post.install_steps`, so the generated
  cask carries Homebrew's declarative `postflight_steps` stanza (`on_macos`,
  `run`) instead of a Ruby `postflight` block. Homebrew's `Cask/InstallSteps`
  cop rejects the legacy block, which failed the tap's `brew style` on the
  0.5.0 cask push (Apple silicon runner only; install was unaffected).
  Homebrew master adds a `Cask/ZapNotRequired` cop that rejects the
  `# No zap stanza required` comment v2.19.0 still renders; the fix is on
  GoReleaser's main branch and waits for its next stable release.

## [0.5.0] - 2026-11-01

### Added

- Three synthetic samples under `examples/`, one defect each:
  `homoglyph.x12` (EL1005), `shortcount.x12` (EL3006), and
  `mixed-endings.psv` (EL2001). They are the samples the
  [field guide to invisible EDI defects](https://flexinfer.ai/blog/invisible-edi-defects-field-guide)
  runs. `TestExamplesMatchTheirTranscripts` runs every documented `examples/`
  command from inside that directory and compares the whole output and exit
  status, so a reworded message or a new finding fails before a published
  transcript goes stale.
- EDIFACT trailer recounts in `fix` and the Go `Fix` API: UNT-1 (EL7003),
  UNE-1 (EL7004), and UNZ-1 (EL7005). Repairs preserve references, payload,
  release escapes, service characters, and whitespace. Structurally ambiguous
  or truncated files receive no count edits. Dry-run diffs and rule pages
  explain the repairs; control-reference mismatches remain unresolved.
  See [#20](https://github.com/crb2nu/edilint/issues/20).
- Synthetic EDIFACT fixtures through `gen edifact --messages N` and
  `GenerateOptions{Kind: "edifact"}`. Fictional ORDERS examples have a test
  interchange, unique message references, and matching UNT/UNZ counts.
  EL7003, EL7005, and EL7006 can each inject one targeted envelope error.
  Output streams with bounded memory; existing fixture defaults are unchanged.
  See [#19](https://github.com/crb2nu/edilint/issues/19).
- Synthetic 835 remittance fixtures through `gen 835 --claims N` and
  `GenerateOptions{Kind: "835"}`. Fictional claim and service payments balance
  with the remittance total using integer arithmetic. The format shares X12
  envelope checks and targeted defects, streams up to the existing count limit,
  and preserves the existing 837P and HL7v2 defaults.
  See [#18](https://github.com/crb2nu/edilint/issues/18).
- Targeted fixture defects through repeatable `gen --defect ID` options and
  `GenerateOptions.Defects`. X12 supports EL3005–EL3008 and HL7v2 supports
  EL6003–EL6004. Each selected defect produces one matching finding; supported
  combinations are deterministic and count defects round-trip through `fix`.
  Invalid selections fail before output and clean defaults retain their bytes.
  See [#17](https://github.com/crb2nu/edilint/issues/17).
- Deterministic synthetic fixtures through `edilint gen 837p --claims N`,
  `edilint gen hl7v2 --messages N`, and the streaming `Generate` Go API.
  Fictional identities, test usage indicators, matching envelope controls,
  recounted trailers, and explicit date/control options support reproducible
  parser and pipeline tests. These are structural examples, not a claim of
  implementation-guide compliance. Invalid options and output failures return
  errors. See [#16](https://github.com/crb2nu/edilint/issues/16).

### Security

- CI and release builds use Go 1.26.10 (`.go-version`, the `.go-base` image,
  the GitHub workflows through `go-version-file`). govulncheck refused 1.26.9
  with GO-2026-6809 (`crypto/x509` distrusts compromised intermediate
  certificates; reachable from `Generate` through the writer flush path) and
  the October standard-library advisories before it. The Go 1.23
  compatibility job is unchanged.

### Fixed

- `fix` strips every consecutive leading UTF-8 byte order mark in one EL1001
  repair, and the repair message says how many it took. `Fix` removed one per
  pass, so a file that began with two marks still began with one after the
  first pass and was repaired again by the second, contrary to the documented
  idempotence. `FuzzEdifact` found such an input in GitHub `ci` run
  40544409969 on 2026-10-27; it is now a committed seed under
  `testdata/fuzz/FuzzEdifact/`. UTF-16 marks are still left alone.
- The README's example transcripts match the binary again: finding lines end
  with the rule-reference link they have printed since 0.4.0, and the `stats`
  example's segment histogram includes the ST segment its total already
  counted. `TestExamplesMatchTheirTranscripts` now pins them.

## [0.4.1] - 2026-09-25

### Added

- The browser build ships as a release asset, `edilint_<version>_wasm.tar.gz`:
  `edilint.wasm`, the matching `wasm_exec.js`, the license, and the eight
  sample fixtures the browser playground offers. A downstream site can now
  track a release instead of building the module from a checkout. The release
  rehearsal verifies the archive alongside the six CLI targets.

## [0.4.0] - 2026-09-23

### Added

- A generated Markdown reference for all 48 rules, with executable examples,
  repair and suppression guidance, acknowledgment codes, and a drift guard.
  `make rulesdoc` regenerates the pages for reading in the repository.
- A gated release pipeline with exact-commit CI verification, dated release
  notes, reachable-vulnerability scanning, archive checksum and content checks,
  packaged CLI smoke tests on Linux/macOS/Windows, and a two-platform container
  rehearsal. Validated main commits and release tags mirror separately.
  [Releasing](docs/releasing.md) documents rehearsal, publication, and recovery.
- Streaming statistics through `StatsReader`, `StatsFile`, and `edilint stats`,
  with configurable record and state limits and a 2 GiB memory acceptance test.
- Acknowledgment cross-references for EDIFACT CONTRL and qualified HL7v2 ACK
  guidance, including public sources and the limits of batch/file reporting.

- Bounded-memory linting through `LintReader`, `LintFile`, and the lint CLI.
  File-wide checks replay regular files; nonseekable readers use a private,
  temporary disk spool that is removed before returning. Configurable record,
  index-entry, and state-byte limits return an operational error rather than a
  partial report (`--max-record-bytes`, `--max-state-entries`,
  `--max-state-bytes`). Reader parity fuzzing and benchmarks run in CI;
  `make stream-check` verifies a synthetic 2 GiB input under a 128 MiB heap budget.

- Seeded parser fuzz tests and bounded CI mutation runs for X12, HL7v2 batches,
  EDIFACT, delimited and fixed-width files, and automatic format detection.
  `make bench` records lint throughput and memory allocations; allocation
  budgets gate regressions on clean, malformed, and scaling workloads.

- A generated [rule reference](https://crb2nu.github.io/edilint/) covering every
  rule with a failing example, repair guidance, and false-positive notes.
  `make docs` rebuilds it and `make docs-check` detects drift. Text diagnostics,
  GitHub annotations, JUnit findings, and SARIF rules link to the reference;
  `RuleURL` resolves rule identifiers and names without changing JSON reports.

- A WebAssembly build, `cmd/edilint-wasm`, so a web page can lint pasted
  X12, HL7v2, EDIFACT and delimited text without sending it anywhere. It
  exposes `edilintLint`, `edilintFmt`, `edilintFix`, `edilintRules`,
  `edilintExplain` and `edilintVersion` on the page's global object, every
  one a JSON-string-in, JSON-string-out function, and shares the command
  line's option vocabulary and report document. `make wasm` builds
  `dist/wasm/edilint.wasm` next to the Go runtime's `wasm_exec.js`.
- `UnifiedDiff`, the diff renderer the fix dry run prints, is now part of the
  library so that every front end renders the same diff.

### Fixed

- HL7 formatting rejects output that would promote an embedded byte-order mark
  to a file header, preserving idempotence and the meaning of record bytes.
- The container image includes a temporary directory so streamed stdin can be
  spooled for file-wide lint checks.
- Fixed-width layouts whose combined field widths overflow an integer now
  produce a layout error instead of crashing when a count rule reads a field.
- X12 formatting rejects ISA headers that contain their declared segment
  terminator inside the header, avoiding output that cannot be formatted again.
  Non-ASCII terminator bytes are preserved instead of being re-encoded as UTF-8.

- `--version`, the SARIF tool version and the MCP server's reported version
  now fall back to the module build information when the binary was built
  without release ldflags, so `go install github.com/crb2nu/edilint/cmd/edilint@v0.3.0`
  reports `0.3.0` rather than `dev`, and a build from a checkout reports `dev`
  qualified with its commit.

## [0.3.0] - 2026-09-03

### Added

- `edilint fmt`: canonical layout for X12 interchanges and HL7v2 messages and
  batches — one segment per line, closed by its terminator and a single LF,
  inter-record whitespace normalized away. The default prints to standard
  output, `--write` rewrites in place, and `--check` prints the name of each
  file that is not already canonical and exits 1 if there were any.
  Formatting is layout only and idempotent: the bytes inside a record are
  never touched, so defects — a byte order mark, a wrong count, an
  unterminated final X12 segment — pass through and still lint as findings.
- `edilint fix`: mechanical repairs, each tied to the one rule it clears and
  each the smallest byte edit that clears it. The safe tier strips a UTF-8
  byte order mark (`EL1001`), normalizes line terminators to the dominant
  style and appends a missing final one (`EL2001`, `EL2002`), closes an
  unterminated trailing X12 segment and normalizes inter-segment whitespace
  (`EL2003`, `EL2004`), rewrites SE01, GE01, IEA01, BTS-1 and FTS-1 to their
  recounted totals (`EL3006`, `EL3007`, `EL3008`, `EL6003`, `EL6004`), and
  zero-pads an ISA10 or GS05 time one leading zero short of valid (`EL3010`).
  `--unsafe` adds homoglyph-to-ASCII substitution (`EL1005`), skipping any
  lookalike whose ASCII form is a structural character of the file. The
  default is a dry run that describes each pending repair and prints a
  unified diff; `--write` applies exactly what the dry run showed, and unsafe
  repairs print their diff even then. Input the tool cannot read — binary, or
  behind a UTF-16 byte order mark — comes back untouched.
- `Canonical` and `Fix` in the library, carrying both subcommands.
- `edilint diff a.x12 b.x12`, a structural, element-level comparison of two
  X12 files for vendor spec disputes. Segments align by their position within
  the envelope hierarchy — interchange, functional group, transaction set —
  never by byte offset, and differences are reported as a path plus the X12
  element designator with both values. Terminator style, whitespace after
  terminators and trailing whitespace inside elements are ignored unless
  `--strict`, which reports them marked `cosmetic`; trailing empty elements
  are never a difference. Exit status mirrors the linter: 0 structurally
  identical, 1 differences found, 2 the comparison could not be made. `--json`
  writes a versioned document, currently version 1, committed as
  `schema/diff.v1.schema.json`.
- `edilint stats <file>...`, a census of interchange files: for X12 the
  interchange, functional group and transaction set counts by GS01 and ST01
  code, control-number ranges (ISA13, GS06, ST02), envelope date ranges
  (ISA09, GS04), the declared separators and the narrowest X12 character-set
  profile that admits every character observed; for any format the size,
  record count and record histogram, one section per file. A census is a
  report, not a gate: it exits 0 whatever the files contain, 2 only when a
  file could not be read. `--json` writes a versioned document, currently
  version 1, committed as `schema/stats.v1.schema.json`.
- `edilint mcp` serves the checks over the Model Context Protocol on standard
  input and output, so a coding agent can lint the files it generates without
  shelling out. Four read-only tools: `lint_file`, `lint_text`, `list_rules`
  and `explain_rule`. The lint tools take the same tuning as the flags and
  return the command line's text diagnostics plus the `--json` document and an
  `exit_status`; findings are capped at 200 per file unless asked otherwise,
  with exact summary counts either way. Both protocol generations are spoken,
  the `initialize` handshake of revisions 2025-11-25 and earlier and the
  per-request metadata of 2026-07-28, using the standard library only. The
  server makes no network connection and reads only the files a call names.
- Every X12 rule is cross-referenced to the acknowledgment a trading partner
  returns for the defect it catches: TA1 note codes (TA105) and 999 codes at
  group, transaction set, segment and element level (AK905, IK502, IK304,
  IK403). The mapping is attached to the rule catalog (`RuleDoc.Acks`,
  `RuleAcks`), rendered by `RuleHelp`, carried as the `help` text of every
  SARIF rule, reported by the MCP server's `explain_rule` tool, and tabled in
  the README. Rules outside X12 have no entry.

## [0.1.0] - 2026-08-15

### Added

- X12 EDI, HL7v2, delimited and fixed-width linting across six check classes:
  character hygiene, terminator consistency, X12 envelope integrity, declared
  record counts, field-count consistency and fixed-width layout conformance.
- HL7v2 batch structure checks (`EL6xxx`): FHS/FTS and BHS/BTS pairing, BTS-1
  and FTS-1 recounts, and field-separator and encoding-character consistency
  across every FHS, BHS and MSH header in a file. A stream of bare MSH messages
  is valid without an envelope and produces no batch findings.
- EDIFACT envelope checks (`EL7xxx`) behind a new detected `edifact` format:
  UNB/UNZ, UNG/UNE and UNH/UNT pairing, UNT-1/UNE-1/UNZ-1 recounts,
  control-reference matching (UNB-5/UNZ-2, UNG-5/UNE-2, UNH-1/UNT-2), and
  validation of the UNA service string advice, whose declared separators —
  including a moved segment terminator and the release character — govern how
  the file is read. An unterminated final segment is reported as truncation
  (`EL2006`). Detection requires `UNA`/`UNB` to be followed by a separator, so
  a delimited file whose first field starts with those letters is not misread.
- `--json` output, documented and versioned, currently schema version 3. The
  shape is committed as a JSON schema in `schema/report.v3.schema.json`, and
  the test suite holds the schema and the structs to each other.
- `--output <name>` selects the output format: `text` (the default diagnostic
  lines), `json` (`--json` remains as shorthand), `sarif` (SARIF 2.1.0 for
  GitHub code scanning, rule catalog embedded), `junit` (JUnit XML for CI test
  panels: a testsuite per file, a testcase per finding, clean files as passing
  cases) and `github` (one GitHub Actions workflow-command annotation per
  finding). Every format goes to standard output, and none of them changes
  what a run finds or how it exits. Severities keep their names where the
  target vocabulary has them; `info` becomes SARIF `note`, JUnit `skipped` and
  Actions `notice`, rendered but never gating, the same contract it has
  everywhere else. When `--max-findings` drops findings, `junit` adds a
  failing testcase and `github` a `::notice` saying how many, so truncated
  output cannot read as complete.
- Exit statuses suitable for gating a send script: 0 clean, 1 findings, 2 the
  tool could not do its job.
- `--count-rule`, `--layout`, `--charset`, `--disable`, `--max-findings` and
  `--type-field` for tuning a run to a partner's conventions.
- Stable rule identifiers of the form `EL####`, grouped by check class:
  `EL1xxx` character hygiene, `EL2xxx` terminators, `EL3xxx` X12 envelope,
  `EL4xxx` counts, `EL5xxx` fixed-width layouts. `EL6xxx` and `EL7xxx` are
  reserved for HL7v2 batch and EDIFACT envelope structure. Every finding carries
  its identifier in both the text and the JSON output, and `--list-rules` prints
  it as the first column.
- `--disable` accepts an identifier as well as a rule name or a class.
- A third severity, `info`, for findings that are printed but never fail a run.
  No rule ships with it; it is what a configuration file downgrades a rule to.
- `.edilint.yml` configuration file, read from the working directory, holding
  `format`, `delimiter`, `charset`, `type-field`, `max-findings`,
  `allow-warnings`, `layout`, `disable`, `severity` and `count-rules`.
  `--config` names another file and `--no-config` ignores it. Flags overrule the
  file, except that `--disable` and `--count-rule` add to it. The file must be
  UTF-8 with LF or CRLF line endings (a leading UTF-8 byte order mark is
  tolerated, UTF-16 is rejected), and a duplicate key at either level, an
  unknown setting and an unparsable value are all errors naming the line. A
  fuzz target holds the reader to that contract, and CI runs a bounded pass of
  it.
- `--write-baseline <file>` records the findings a set of files produces now,
  and `--baseline <file>` reports only what is not in that recording. Entries
  hold no line or column and ignore the unquoted numbers inside a message, so
  they survive edits above them and statistics that shift as a file grows.
  Quoted values and the code point of a character finding are part of the
  match, so swapping one defect for another — a different bad date, control
  number or homoglyph — is still reported. Identical findings collapse into
  one entry with a count, so one more of the same defect is reported too. The
  document is sorted and carries no timestamp, so re-recording an unchanged
  set produces the same bytes.
- Release engineering: pushing a `v*` tag builds and publishes archives for
  darwin, linux and windows on amd64 and arm64 via goreleaser, a Homebrew
  cask in `crb2nu/homebrew-tap` (skipped cleanly until the tap and its
  token exist), and a from-scratch Docker image at `ghcr.io/crb2nu/edilint` —
  a static binary and nothing else, because a linter that makes no network
  calls needs no CA bundle, shell or libc. `goreleaser check` runs in CI so
  the release configuration cannot drift between tags. A pre-commit hook
  definition lets `pre-commit` shops pin a released tag and lint interchange
  files before they are committed.

### Changed

- The X12 character-set default is `extended`; `--charset basic` is the opt-in
  strict profile.
- `--max-findings` bounds printed output only. Findings are counted in full, so
  the exit status and the summary never depend on it.
- A file that cannot be read no longer discards the findings already computed
  for the files that could. The run still exits 2.
- Diagnostic lines now name the rule identifier alongside the rule name:
  `error: [EL3006 envelope.segment-count] ...`. Both are greppable.
- The JSON schema is version 3. Findings gained `id`, summaries gained `infos`,
  and `severity` widened to include `info`. The documented policy for the
  version field now covers additions as well as removals and changes of
  meaning, since a consumer pinned to a version can meet any of them.
- A `--disable` entry that names no rule, identifier or class is a usage error
  rather than a silent no-op.

### Fixed

- Bounded finding retention. A defect-dense input, such as a binary file caught
  by a shell glob, used to allocate one finding per offending byte; 8 MB of
  binary input peaked above 3 GB of resident memory.
- Input that is not text is now reported once and skipped, rather than producing
  one finding per byte.
- A clean file emits `"findings": []` rather than `null`, so the documented `jq`
  pipeline works on clean input.
- `Lint` no longer panics on a caller-built `Layout` or `CountRule` that the CLI
  would have rejected. Both are validated and reported as findings.
- An unusable `Options.Delimiter` is reported instead of being silently ignored.
