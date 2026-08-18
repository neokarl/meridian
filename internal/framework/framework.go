// Package framework serves and enforces the generated framework descriptor.
// The machine-readable contract (framework.json), the manifest JSON Schema, and
// the agent guide (llms.txt) are produced by ./tools/schemagen and
// embedded here, then served over HTTP and used to validate plugin manifests at
// runtime — so the published contract and the enforced contract are one and the
// same artifact.
package framework

import _ "embed"

//go:embed data/framework.json
var frameworkJSON []byte

//go:embed data/manifest.schema.json
var manifestSchemaJSON []byte

//go:embed data/llms.txt
var llmsTxt []byte

//go:embed docs.html
var docsHTML []byte

// The embedded artifacts are served by RegisterRoutes (serve.go) and the schema
// drives ValidateManifest (validate.go).
