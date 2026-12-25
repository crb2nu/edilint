package main

import (
	"errors"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The browser front end sits behind a js && wasm build tag, so no host build
// or test compiles it. These tests cross-compile it from the host and extend
// the v1.0 "zero network" promise in ROADMAP.md to it.

// runBrowserGo runs the go tool in this package's directory with GOOS=js,
// GOARCH=wasm and CGO_ENABLED=0 and returns its standard output. A failure
// reports the tool's standard error.
func runBrowserGo(t *testing.T, args ...string) string {
	t.Helper()
	if runtime.GOOS == "js" {
		t.Skip("running under js; cannot run the go tool")
	}
	goTool, err := osexec.LookPath("go")
	if err != nil {
		t.Skip("go tool not found on PATH; cannot cross-compile the browser build")
	}
	cmd := osexec.Command(goTool, args...)
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		msg := err.Error()
		var ee *osexec.ExitError
		if errors.As(err, &ee) {
			msg += ": " + strings.TrimSpace(string(ee.Stderr))
		}
		t.Fatalf("GOOS=js GOARCH=wasm go %s: %s", strings.Join(args, " "), msg)
	}
	return string(out)
}

// isNetworkPackage reports whether pkg is net, a net/... package or crypto/tls.
func isNetworkPackage(pkg string) bool {
	return pkg == "net" || pkg == "crypto/tls" || strings.HasPrefix(pkg, "net/")
}

func TestIsNetworkPackage(t *testing.T) {
	tests := []struct {
		pkg  string
		want bool
	}{
		{"net", true},
		{"net/http", true},
		{"net/netip", true},
		{"net/http/httptrace", true},
		{"crypto/tls", true},
		{"crypto/sha256", false},
		{"network", false},
		{"netip", false},
		{"github.com/crb2nu/edilint/net", false},
		{"syscall/js", false},
	}
	for _, tt := range tests {
		if got := isNetworkPackage(tt.pkg); got != tt.want {
			t.Errorf("isNetworkPackage(%q) = %v, want %v", tt.pkg, got, tt.want)
		}
	}
}

func TestBrowserBuildCompiles(t *testing.T) {
	out := filepath.Join(t.TempDir(), "edilint.wasm")
	runBrowserGo(t, "build", "-o", out, ".")
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("go build wrote no binary: %v", err)
	}
}

func TestBrowserBuildLinksNoNetwork(t *testing.T) {
	var offenders []string
	for _, pkg := range strings.Fields(runBrowserGo(t, "list", "-deps", ".")) {
		if isNetworkPackage(pkg) {
			offenders = append(offenders, pkg)
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("the browser build links network packages: %s", strings.Join(offenders, ", "))
	}
}
