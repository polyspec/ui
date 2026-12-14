package a2ui

import _ "embed"

// The contracts of the kit, as scripts/catalog.mjs copies them from contracts/ui: its components, its tokens and the catalog of its
// components for A2UI.
var (
	//go:embed contracts/components.json
	ComponentsContract []byte
	//go:embed contracts/tokens.json
	TokensContract []byte
	//go:embed contracts/catalog.json
	CatalogContract []byte
)
