/** The contracts of `contracts/ui`, as the library reads them. */
export type Value = string | number | boolean | null | undefined | readonly Value[] | { readonly [key: string]: Value };
export type Css = { readonly [word: string]: Value };
export type When = { readonly [key: string]: string | number | boolean | readonly (string | number | boolean)[] | { readonly above: number } };
export type Template = {
  readonly piece: "box" | "text" | "icon" | "field" | "image" | "slot" | "view";
  readonly css?: Css; readonly when?: When; readonly each?: string; readonly slot?: string; readonly set?: string;
  readonly variants?: readonly { readonly when: When; readonly css: Css }[];
  readonly children?: readonly Template[];
  readonly [content: string]: unknown;
};
export type Property = { readonly type: string; readonly values?: readonly string[]; readonly default?: Value };
export type Component = { readonly about: string; readonly props: { readonly [name: string]: Property }; readonly root: Template };
export type Components = { readonly [name: string]: Component };
export type Tokens = {
  readonly unit: number; readonly space: readonly number[]; readonly line: number; readonly corner: { readonly [name: string]: number };
  readonly text: { readonly [step: string]: readonly [number, number] }; readonly weight: { readonly [name: string]: number };
  readonly color: { readonly [name: string]: { readonly light: string; readonly dark: string } }; readonly hue: readonly string[]; readonly onHue: string;
  readonly layer: { readonly gap: number; readonly edge: number }; readonly move: { readonly arrow: number; readonly scroll: number };
};

/** A component of a screen with the values of its properties. A property of components holds elements. */
export type Element = { readonly component: string; readonly id?: string; readonly props?: { readonly [name: string]: unknown }; readonly weight?: number };

/** A piece whose values are read: what a drawing function gets. */
export type Piece = {
  piece: "box" | "text" | "icon" | "field" | "image" | "view";
  /** The element that the piece is of: its `id`, or the way to it from the one that holds it, such as `/children/0`. */
  at: string;
  css: { [word: string]: Value };
  /** What changes while the pointer is over the piece, and while it takes the keys. */
  states?: { [state in "hover" | "focus"]?: { [word: string]: Value } };
  content?: { [name: string]: Value };
  children?: Piece[];
};
