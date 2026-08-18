package framework

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/neokarl/sdk-go/contracts"
)

// manifestSchema is compiled once from the embedded schema at package init. The
// embedded schema is generated (docsgen), so a compile failure is a build/gen
// bug, not runtime input — hence panic.
var manifestSchema = compileManifestSchema()

func compileManifestSchema() *jsonschema.Schema {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(manifestSchemaJSON))
	if err != nil {
		panic(fmt.Sprintf("framework: embedded manifest schema is not valid JSON: %v", err))
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("manifest.schema.json", doc); err != nil {
		panic(fmt.Sprintf("framework: add schema resource: %v", err))
	}
	s, err := c.Compile("manifest.schema.json")
	if err != nil {
		panic(fmt.Sprintf("framework: compile manifest schema: %v", err))
	}
	return s
}

// ValidateManifest checks a plugin manifest against the generated JSON Schema —
// the same schema published at /manifest.schema.json. This is the structural
// gate (types, enums, required fields); the registry service additionally
// enforces the semantic rules (semver, conditional entry, api shape).
func ValidateManifest(m contracts.ServiceManifest) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("manifest is not valid JSON: %w", err)
	}
	if err := manifestSchema.Validate(inst); err != nil {
		return fmt.Errorf("manifest fails schema: %w", err)
	}
	return nil
}
