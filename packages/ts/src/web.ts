import catalog from "../../../contracts/ui/catalog.json" with { type: "json" };
import components from "../../../contracts/ui/components.json" with { type: "json" };
import tokens from "../../../contracts/ui/tokens.json" with { type: "json" };

/** The contracts of the kit, for a page that takes the kit as one file. */
export const contracts = { components, tokens, catalog };
export * from "./index.ts";
export * from "./screen.ts";
