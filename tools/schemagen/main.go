// Command schemagen generates the contract artifacts this host serves and
// enforces. It emits three files into -out:
//
//   - manifest.schema.json — JSON Schema for the plugin ServiceManifest,
//     reflected from contracts.ServiceManifest. This is not documentation: it
//     is the admission gate. internal/framework embeds it and every plugin
//     install is validated against it, so the published contract and the
//     enforced contract are the same artifact.
//   - framework.json       — the descriptor served at /api/v1/framework:
//     contract version, schema reference, and the enforced rules.
//   - llms.txt             — a compact guide for an agent generating a plugin
//     against *this running host*, naming its live endpoints.
//
// The SDK's Go API reference is deliberately not here. It is generated from the
// SDK's own source by github.com/neokarl/sdk-go/cmd/apidoc and published on the docs
// site — a host repo documenting a library it merely imports was backwards, and
// meant this tool had to reach into a sibling checkout to do its job.
//
// Output is deterministic (no timestamps, everything sorted) so a CI regen +
// diff check can guarantee the artifacts never drift from the code.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/neokarl/sdk-go/contracts"
)

// Framework is the descriptor written to framework.json and served at
// /api/v1/framework.
type Framework struct {
	Framework      string           `json:"framework"`
	Version        string           `json:"version"`
	ManifestSchema string           `json:"manifestSchemaRef"`
	ReferenceURL   string           `json:"referenceUrl"`
	Rules          []contracts.Rule `json:"rules"`
}

// referenceURL is where the Go API reference lives now that it is generated
// from the SDK rather than from here. pkg.go.dev rather than the docs site:
// it needs no hosting of ours and works the moment the module is published.
const referenceURL = "https://pkg.go.dev/github.com/neokarl/sdk-go"

func main() {
	out := flag.String("out", "internal/framework/data", "output directory for generated artifacts")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o755); err != nil {
		fatal(err)
	}

	schema := manifestSchema()
	if err := writeJSON(filepath.Join(*out, "manifest.schema.json"), schema); err != nil {
		fatal(err)
	}

	fw := Framework{
		Framework:      "github.com/neokarl/sdk-go",
		Version:        contracts.Version,
		ManifestSchema: "manifest.schema.json",
		ReferenceURL:   referenceURL,
		Rules:          contracts.Rules(),
	}
	if err := writeJSON(filepath.Join(*out, "framework.json"), fw); err != nil {
		fatal(err)
	}

	if err := os.WriteFile(filepath.Join(*out, "llms.txt"), []byte(renderLLMS(fw, schema)), 0o644); err != nil {
		fatal(err)
	}

	fmt.Printf("schemagen: wrote manifest.schema.json, framework.json, llms.txt to %s\n", *out)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "schemagen:", err)
	os.Exit(1)
}
