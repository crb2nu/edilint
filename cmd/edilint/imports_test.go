package main

import (
	osexec "os/exec"
	"strings"
	"testing"
)

// TestNoNetworkImports enforces the v1.0 "zero network" promise in ROADMAP.md:
// the edilint command must not link net, any net/... package, or crypto/tls,
// directly or through a dependency.
func TestNoNetworkImports(t *testing.T) {
	goTool, err := osexec.LookPath("go")
	if err != nil {
		t.Skip("go tool not found on PATH; cannot list the command's dependencies")
	}
	out, err := osexec.Command(goTool, "list", "-deps", ".").Output()
	if err != nil {
		msg := err.Error()
		if ee, ok := err.(*osexec.ExitError); ok {
			msg += ": " + strings.TrimSpace(string(ee.Stderr))
		}
		t.Fatalf("go list -deps .: %s", msg)
	}
	var offenders []string
	for _, pkg := range strings.Fields(string(out)) {
		if pkg == "net" || pkg == "crypto/tls" || strings.HasPrefix(pkg, "net/") {
			offenders = append(offenders, pkg)
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("edilint links network packages: %s", strings.Join(offenders, ", "))
	}
}
