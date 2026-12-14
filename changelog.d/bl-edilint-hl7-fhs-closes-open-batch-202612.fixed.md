- An HL7v2 `FHS` that arrives while a batch is still open now closes that
  batch and reports it as `EL6001` (`hl7batch.unclosed`), just as the end of
  input does. Messages and a `BTS` from the next file are no longer counted into
  the old batch, which used to hide the stray message and check `BTS-1` against
  messages from both files (`hl7batch.go`, `hl7batch_test.go`).
