- A test fails the build if the `edilint` command links `net`, any `net/...`
  package or `crypto/tls`, enforcing the v1.0 "zero network" promise
  (`cmd/edilint/imports_test.go`).
