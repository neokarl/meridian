package main

import (
	"fmt"
	"sort"
	"strings"
)

// renderLLMS produces a compact, agent-oriented guide from the same data as
// framework.json.
//
// This is the guide for an agent writing a plugin against *this running host*:
// it names live endpoints and the rules this deployment enforces. The SDK's
// own llms.txt, on the docs site, teaches the library. The two are different
// documents for different moments and should not be merged — an agent with only
// the library guide does not know what this host will reject, and an agent with
// only this one does not know how to write the code.
//
// Kept token-efficient: it points at the machine-readable artifacts for detail
// rather than duplicating them.
func renderLLMS(fw Framework, schema map[string]any) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# %s — platform guide for AI agents (contract v%s)\n\n", fw.Framework, fw.Version)
	b.WriteString("You are generating a plugin/service for this platform. A plugin ships a ")
	b.WriteString("ServiceManifest and optionally a gRPC service and/or a REST API. The platform ")
	b.WriteString("validates the manifest at load; obey the enforced rules below.\n\n")

	b.WriteString("## Manifest (what you declare)\n\n")
	if req, ok := schema["required"].([]string); ok {
		b.WriteString("Required: " + strings.Join(req, ", ") + "\n")
	}
	if props, ok := schema["properties"].(map[string]any); ok {
		names := make([]string, 0, len(props))
		for n := range props {
			names = append(names, n)
		}
		sort.Strings(names)
		b.WriteString("All fields: " + strings.Join(names, ", ") + "\n")
	}
	b.WriteString("Full JSON Schema (also the runtime validator): GET /manifest.schema.json\n\n")

	b.WriteString("## Platform services you can call\n\n")
	b.WriteString("The services currently installed (built-in or third-party) are discovered at\n")
	b.WriteString("runtime from the registry catalog: GET /api/v1/services. Each built-in service\n")
	b.WriteString("has an ergonomic Go client — import platform/clients/user, build it over a\n")
	b.WriteString("connected client (client.New(ctx, platformURL)), and call user.New(c).Get(ctx, id).\n\n")

	b.WriteString("## Writing the code\n\n")
	fmt.Fprintf(&b, "The SDK API reference is at %s — start there for how to\n", fw.ReferenceURL)
	b.WriteString("build a service. This document covers only what *this host* requires of it.\n\n")

	b.WriteString("## Rules (enforced)\n\n")
	for _, r := range fw.Rules {
		fmt.Fprintf(&b, "- [%s] %s (%s; enforced by %s)\n", r.Severity, r.Description, r.ID, r.EnforcedBy)
	}

	b.WriteString("\nFull machine-readable contract: GET /api/v1/framework\n")
	return b.String()
}
