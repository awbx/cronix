// Command conformance-adapter is the cronix conformance adapter for the Go
// implementation.
//
// It implements the three-subcommand stdin/stdout contract documented in
// spec/conformance/README.md so the language-neutral runner
// (go/cmd/conformance) can drive the Go library API and verify it agrees
// with every conformance vector byte-for-byte — the same way
// ts/packages/sdk/test/conformance-adapter.mjs does for the TypeScript SDK.
//
// Usage (from the repo root):
//
//	go run ./go/cmd/conformance \
//	  --vectors spec \
//	  --adapter "go run ./go/cmd/conformance-adapter"
//
// Exit codes:
//
//	0  the subcommand ran; its outcome (including a conformance failure)
//	   is reported on stdout per the contract
//	2  adapter-level error — unknown subcommand, unreadable stdin, malformed
//	   adapter input
package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/awbx/cronix/go/internal/auth"
	"github.com/awbx/cronix/go/internal/manifest"
)

type signInput struct {
	Secret    string `json:"secret"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	BodyB64   string `json:"bodyB64"`
	Timestamp int64  `json:"timestamp"`
}

type verifyInput struct {
	Secrets        []string `json:"secrets"`
	Method         string   `json:"method"`
	Path           string   `json:"path"`
	BodyB64        string   `json:"bodyB64"`
	Header         string   `json:"header"`
	Now            int64    `json:"now"`
	MaxSkewSeconds int      `json:"maxSkewSeconds"`
}

func main() {
	if len(os.Args) < 2 {
		fail("missing subcommand; expected one of manifest-canonicalize, auth-sign, auth-verify")
	}
	subcommand := os.Args[1]

	stdin, err := io.ReadAll(os.Stdin)
	if err != nil {
		fail(fmt.Sprintf("read stdin: %v", err))
	}

	switch subcommand {
	case "manifest-canonicalize":
		manifestCanonicalize(stdin)
	case "auth-sign":
		authSign(stdin)
	case "auth-verify":
		authVerify(stdin)
	default:
		fail(fmt.Sprintf("unknown subcommand %q; expected one of manifest-canonicalize, auth-sign, auth-verify", subcommand))
	}
}

// manifestCanonicalize emits the canonical normalized JSON for a valid
// manifest, or {"error":{"paths":[...]}} for an invalid one. Per the
// contract, invalid input is a successful adapter run — the verdict travels
// in the payload, not the exit code.
func manifestCanonicalize(stdin []byte) {
	parsed, err := manifest.Parse(stdin)
	if err != nil {
		var mErr *manifest.Error
		if !errors.As(err, &mErr) {
			fail(fmt.Sprintf("manifest.Parse returned a non-*manifest.Error: %v", err))
		}
		// The runner matches vector errorPaths against these strings, so
		// join the path segments the same way the TS adapter does.
		paths := make([]string, 0, len(mErr.Issues))
		for _, issue := range mErr.Issues {
			paths = append(paths, strings.Join(issue.Path, "/"))
		}
		writeJSON(map[string]any{"error": map[string]any{"paths": paths}})
		return
	}

	canonical, err := manifest.Canonicalize(manifest.ApplyDefaults(parsed))
	if err != nil {
		fail(fmt.Sprintf("canonicalize: %v", err))
	}
	os.Stdout.Write(canonical)
}

func authSign(stdin []byte) {
	var in signInput
	decodeInput(stdin, &in)

	result, err := auth.Sign(auth.SignOptions{
		Secret:    in.Secret,
		Method:    in.Method,
		Path:      in.Path,
		Body:      decodeBody(in.BodyB64),
		Timestamp: in.Timestamp,
	})
	if err != nil {
		fail(fmt.Sprintf("sign: %v", err))
	}
	// Raw text, no trailing newline — the runner compares the whole stream.
	io.WriteString(os.Stdout, result.Header)
}

func authVerify(stdin []byte) {
	var in verifyInput
	decodeInput(stdin, &in)

	result, err := auth.Verify(auth.VerifyOptions{
		Secrets:        in.Secrets,
		Method:         in.Method,
		Path:           in.Path,
		Body:           decodeBody(in.BodyB64),
		Header:         in.Header,
		Now:            in.Now,
		MaxSkewSeconds: in.MaxSkewSeconds,
	})
	if err != nil {
		writeJSON(map[string]any{"ok": false, "error": errorCode(err)})
		return
	}
	writeJSON(map[string]any{"ok": true, "secret_index": result.SecretIndex})
}

// errorCode maps the auth package's sentinel errors onto the wire codes the
// vectors use. An unmapped error is an adapter bug, not a conformance
// failure — surface it loudly rather than reporting a plausible-looking code.
func errorCode(err error) string {
	switch {
	case errors.Is(err, auth.ErrMalformedHeader):
		return "MalformedHeader"
	case errors.Is(err, auth.ErrStaleTimestamp):
		return "StaleTimestamp"
	case errors.Is(err, auth.ErrSignatureMismatch):
		return "SignatureMismatch"
	default:
		fail(fmt.Sprintf("verify returned an unmapped error: %v", err))
		return "" // unreachable; fail exits
	}
}

func decodeInput(stdin []byte, dst any) {
	if err := json.Unmarshal(stdin, dst); err != nil {
		fail(fmt.Sprintf("parse adapter input: %v", err))
	}
}

func decodeBody(b64 string) []byte {
	if b64 == "" {
		return nil
	}
	body, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		fail(fmt.Sprintf("decode bodyB64: %v", err))
	}
	return body
}

func writeJSON(v any) {
	out, err := json.Marshal(v)
	if err != nil {
		fail(fmt.Sprintf("marshal response: %v", err))
	}
	os.Stdout.Write(out)
}

func fail(msg string) {
	fmt.Fprintf(os.Stderr, "adapter error: %s\n", msg)
	os.Exit(2)
}
