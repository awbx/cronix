package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/awbx/cronix/go/internal/auth"
	"github.com/awbx/cronix/go/internal/manifest"
)

// conformance-adapter implements the CLI contract defined in
// spec/conformance/README.md. It reads a JSON vector from stdin,
// dispatches to the appropriate internal package, and writes the
// result to stdout.
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: conformance-adapter <command> < input.json > output.json")
		os.Exit(1)
	}

	var input map[string]any
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		fmt.Fprintf(os.Stderr, "decode: %v\n", err)
		os.Exit(1)
	}

	var output any
	switch os.Args[1] {
	case "manifest-canonicalize":
		output = manifest.Canonicalize(input)
	case "auth-sign":
		output = auth.Sign(input)
	case "auth-verify":
		output = auth.Verify(input)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		os.Exit(1)
	}

	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		fmt.Fprintf(os.Stderr, "encode: %v\n", err)
		os.Exit(1)
	}
}
