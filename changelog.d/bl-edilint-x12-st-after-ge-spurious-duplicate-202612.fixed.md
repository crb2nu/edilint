- An X12 `ST` that follows its group's `GE` now gets only the "ST appears
  outside a GS functional group" finding. It is no longer checked against the
  closed group's ST02 control numbers (a false `EL3009`) and no longer counts
  toward that group's transaction sets (`x12.go`, `x12_test.go`).
