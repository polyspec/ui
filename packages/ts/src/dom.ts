import type { Piece, Tokens, Value } from "./contract.ts";

/** What an application gives: its icons, its places, and what happens on a press. */
export type Host = {
  /** The colors of the other themes of the application by name. A color that a theme leaves out keeps the one of the place around it. */
  readonly themes?: { readonly [name: string]: Partial<Tokens["color"]> };
  /** The drawing of an icon: a view box and the inside of an svg that uses currentColor. */
  readonly icon: (name: string) => { readonly box: string; readonly svg: string } | undefined;
  readonly view?: (source: string, place: HTMLElement) => void;
};
/** A run of words within a text has a look too, but is no piece of its own. */
type Looked = { readonly piece: Piece["piece"] | "run"; readonly css: Piece["css"]; readonly states?: Piece["states"] };
type Read = { readonly [key: string]: Value };
const px = (v: Value) => (typeof v === "number" ? `${v}px` : String(v));

/** Draws pieces as elements of a document. Every look becomes one class, so equal looks share their rule. */
export class Drawer {
  readonly document: Document; readonly tokens: Tokens; readonly host: Host;
  private readonly sheet: CSSStyleSheet; private readonly classes = new Map<string, string>();
  private readonly prefix: string; private readonly pieces = new WeakMap<object, Piece>();
  private readonly fonts: { readonly [family: string]: string };

  constructor(document: Document, tokens: Tokens, host: Host, fonts: { readonly sans: string; readonly mono: string }) {
    this.document = document; this.tokens = tokens; this.host = host; this.fonts = fonts;
    this.prefix = `ui${document.querySelectorAll("style[data-ui]").length}-`; // another drawer of the document has its own names
    const style = document.createElement("style"); style.dataset["ui"] = ""; document.head.append(style); if (!style.sheet) throw new Error("the document takes no style"); this.sheet = style.sheet;
    const colors = (mode: "light" | "dark", of: Partial<Tokens["color"]> = tokens.color) => Object.entries(of).map(([name, c]) => `--ui-${name}:${c?.[mode]}`).join(";");
    this.rule(`.ui{${colors("light")};color:var(--ui-text);background:var(--ui-page)}`); this.rule(".ui[data-part]{background:none}"); this.rule(`.ui[data-mode=dark]{${colors("dark")}}`);
    for (const [name, of] of Object.entries(host.themes ?? {})) { const at = `[data-theme-of=${JSON.stringify(name)}]`; this.rule(`.ui ${at}{${colors("light", of)};color:var(--ui-text)}`); this.rule(`.ui[data-mode=dark] ${at}{${colors("dark", of)}}`); }
    this.rule(".ui{user-select:none;-webkit-user-select:none}"); this.rule(".ui:focus{outline:none}"); this.rule(".ui *,.ui{box-sizing:border-box;margin:0}"); this.rule(".ui ::placeholder{color:var(--ui-muted);opacity:1}"); this.rule(".ui [popover]{border:0;padding:0;inset:auto;width:auto;height:auto;max-height:none;max-width:none;overflow:visible;color:var(--ui-text);background:none}"); this.rule("@keyframes ui-turn{to{transform:rotate(1turn)}}");
  }

  /** The field that a person is writing in, which keeps its words. */
  writing: HTMLElement | undefined;

  /** The element of a piece with all that it holds. */
  draw(piece: Piece): HTMLElement {
    const el = this.element(piece, (piece.content ?? {}) as Read); this.dress(el, piece);
    for (const child of piece.children ?? []) el.append(this.draw(child));
    return el;
  }

  /** Makes the element of a piece the one of the next piece, and keeps all that can stay: what takes the keys, a selection and a place of scrolling. */
  change(el: HTMLElement, piece: Piece): HTMLElement {
    const was = this.pieces.get(el); if (!was) throw new Error("the element is of no piece");
    const many = (p: Piece) => p.piece === "field" && Number(p.content?.["rows"] ?? 1) > 1 && !p.content?.["secret"], same = was.piece === piece.piece && was.at === piece.at && many(was) === many(piece) && (piece.piece === "box" || piece.piece === "field" || JSON.stringify(was.content) === JSON.stringify(piece.content));
    if (!same) { const next = this.draw(piece); el.replaceWith(next); return next; }
    if (piece.piece === "field") this.write(el as HTMLInputElement, (piece.content ?? {}) as Read);
    this.dress(el, piece);
    if (piece.piece !== "box") return el;
    const old = [...el.children] as HTMLElement[]; let at: Element | null = el.firstElementChild;
    for (const child of piece.children ?? []) {
      const i = old.findIndex((o) => { const p = this.pieces.get(o); return p?.at === child.at && p.piece === child.piece; }), [found] = i < 0 ? [] : old.splice(i, 1);
      if (!found) { el.insertBefore(this.draw(child), at); continue; }
      while (at && at !== found && !old.includes(at as HTMLElement)) at = at.nextElementSibling;
      if (at === found) at = at.nextElementSibling; else el.insertBefore(found, at);
      this.change(found, child);
    }
    for (const gone of old) gone.remove();
    return el;
  }

  /** The piece that an element was drawn for. */
  piece(el: Element | null): Piece | undefined { return el ? this.pieces.get(el) : undefined; }

  private dress(el: HTMLElement, piece: Piece) {
    const content = (piece.content ?? {}) as Read, put = (name: string, v: Value) => { if (v === undefined) el.removeAttribute(name); else if (el.getAttribute(name) !== String(v)) el.setAttribute(name, String(v)); };
    this.pieces.set(el, piece); put("class", this.className(piece)); put("data-piece", piece.piece); put("data-over", piece.css["position"] === "absolute" ? "" : undefined);
    const theme = piece.css["theme"] ? String(piece.css["theme"]) : undefined; if (theme && !this.host.themes?.[theme]) throw new Error(`the application has no theme ${theme}`); put("data-theme-of", theme);
    const role = content["role"], label = role || piece.piece === "field" ? content["label"] ?? (piece.piece === "field" ? content["name"] : undefined) : undefined, chosen = role === "tab" || role === "option";
    put("role", role); put("aria-label", label); put("aria-selected", chosen ? content["checked"] : undefined); put("aria-current", role === "listitem" && content["checked"] === true ? true : undefined); put("aria-checked", chosen || role === "listitem" ? undefined : content["checked"]); put("aria-disabled", content["disabled"]);
    const drag = content["drag"] as Read | undefined;
    put("aria-valuenow", role && drag ? drag["value"] ?? 0 : undefined); put("aria-valuemin", role && drag ? drag["min"] ?? 0 : undefined); put("aria-valuemax", role && drag ? drag["max"] ?? 100 : undefined);
    if (piece.piece === "field") { (el as HTMLInputElement).disabled = content["disabled"] === true; return; }
    put("tabindex", content["press"] || content["drag"] ? 0 : undefined);
  }

  private write(el: HTMLInputElement, content: Read) {
    const text = content["text"] === undefined ? "" : String(content["text"]); if (el !== this.writing && el.value !== text) el.value = text;
    el.placeholder = String(content["placeholder"] ?? "");
  }

  private element(piece: Piece, content: Read): HTMLElement {
    const make = (tag: string) => this.document.createElement(tag);
    switch (piece.piece) {
      case "text": { const el = make("div"); if (Array.isArray(content["runs"])) for (const run of content["runs"] as readonly Read[]) { const part = make("span"); part.textContent = String(run["text"] ?? ""); part.style.lineHeight = "0"; part.className = this.className({ piece: "run", css: { ...(run["strong"] ? { fontWeight: "strong" } : {}), ...(run["code"] ? { fontFamily: "mono", background: "sunken" } : {}), ...(run["url"] ? { color: "accent" } : {}) } }); el.append(part); } else el.textContent = String(content["text"] ?? ""); return el; }
      case "icon": {
        const el = make("div"), name = String(content["icon"] ?? ""), icon = this.host.icon(name); if (!icon) throw new Error(`the application has no icon ${name}`);
        const svg = this.document.createElementNS("http://www.w3.org/2000/svg", "svg"); svg.setAttribute("viewBox", icon.box); svg.setAttribute("width", "100%"); svg.setAttribute("height", "100%"); svg.style.position = "absolute"; svg.innerHTML = icon.svg; el.append(svg); return el;
      }
      case "field": {
        const many = typeof content["rows"] === "number" && content["rows"] > 1 && !content["secret"], // only a field of one line hides its letters
          el = make(many ? "textarea" : "input") as HTMLInputElement & HTMLTextAreaElement;
        this.write(el, content); if (many) el.rows = content["rows"] as number; else { el.type = content["secret"] ? "password" : "text"; el.size = 1; }
        return el;
      }
      case "image": { const el = make("div"), img = make("img") as HTMLImageElement; img.src = String(content["image"] ?? ""); img.alt = String(content["label"] ?? ""); img.style.cssText = "position:absolute;width:100%;height:100%;object-fit:contain;border-radius:inherit"; el.append(img); return el; }
      case "view": { const el = make("div"); this.host.view?.(String(content["view"] ?? ""), el); return el; }
      default: return make("div");
    }
  }

  private rule(text: string) { this.sheet.insertRule(text, this.sheet.cssRules.length); }

  private className(piece: Looked) {
    const key = JSON.stringify([piece.piece, piece.css, piece.states]); let name = this.classes.get(key);
    if (!name) {
      name = `${this.prefix}${this.classes.size.toString(36)}`; this.classes.set(key, name); const base = `.ui .${name}`;
      for (const [suffix, css] of [["", piece.css], [":hover", piece.states?.hover], [":focus-within", piece.states?.focus]] as const) if (css) this.rules(css === piece.states?.focus ? `.ui[data-seen] .${name}` : base, suffix, css, piece, suffix === "");
    }
    return name;
  }

  private rules(base: string, suffix: string, css: { readonly [word: string]: Value }, piece: Looked, first: boolean) {
    const own: string[] = [], edge: string[] = [];
    if (first) {
      if (piece.piece !== "run") own.push("position:relative");
      if (piece.piece === "box") own.push(`display:${css["display"] ?? "flex"}`);
      if (piece.piece === "field") own.push("border:0", "padding:0", "outline:0", "background:none", "resize:none", "width:40px");
      if (piece.piece === "text" || piece.piece === "view" || piece.piece === "image" || piece.piece === "icon") own.push("display:block");
      if (piece.piece === "text") own.push("max-width:100%", "overflow-wrap:anywhere", "text-box:trim-both cap alphabetic"); // a text box holds its letters, not their lines
      if (piece.piece === "icon") own.push("flex-shrink:0");
      if (piece.piece === "icon" || (piece.piece === "text" && css["userSelect"] !== "text")) own.push("pointer-events:none"); // what holds them is pressed
    }
    for (const [word, v] of Object.entries(css)) switch (word) {
      case "display": break;
      case "textStyle": { const [size, line] = this.tokens.text[String(v)] ?? []; own.push(`font-size:${size}px`, `line-height:${line}px`); if (piece.piece === "field") own.push(`min-height:${line}px`); if (!("fontFamily" in css)) own.push(`font-family:${this.fonts["sans"]}`); break; }
      case "fontFamily": own.push(`font-family:${this.fonts[String(v)]}`); break;
      case "fontWeight": own.push(`font-weight:${this.tokens.weight[String(v)]}`); break;
      case "color": case "background": own.push(`${word}:${this.color(v)}`); break;
      case "borderColor": edge.push(`border-color:${this.color(v)}`); break;
      case "borderWidth": edge.push(`border-width:${(v as readonly number[]).map(px).join(" ")}`); break;
      case "borderStyle": edge.push(`border-style:${String(v)}`); break;
      case "borderRadius": own.push(`border-radius:${this.tokens.corner[String(v)]}px`); break;
      case "boxShadow": own.push("box-shadow:0 8px 24px #0004"); break;
      case "outline": own.push("outline:2px solid color-mix(in srgb,var(--ui-focus) 50%,transparent)", "outline-offset:-1px"); break;
      case "animation": own.push("animation:ui-turn 1s linear infinite"); break;
      case "divide": this.rule(`${base}>*+:not([data-over])::before{content:"";position:absolute;pointer-events:none;${css["flexDirection"] === "row" ? "left:0;top:0;bottom:0;width:1px" : "left:0;right:0;top:0;height:1px"};background:${this.color(v)}}`); break;
      case "size": own.push(`width:${px(v)}`, `height:${px(v)}`); break;
      case "padding": case "inset": own.push(`${word}:${(v as readonly number[]).map(px).join(" ")}`); break;
      case "gridTemplateColumns": own.push(`grid-template-columns:repeat(auto-fill,minmax(${px((v as Read)["repeat"])},1fr))`); break;
      case "anchor": case "theme": break;
      case "position": own.push(`position:${String(v)}`, "z-index:1"); break;
      case "userSelect": own.push(`user-select:${String(v)}`, `-webkit-user-select:${String(v)}`, "cursor:text"); break;
      case "flexGrow": if (typeof v === "object") own.push(`flex-grow:${Number((v as Read)["share"])}`, "flex-basis:0", "flex-shrink:1", "min-width:0"); else own.push(`flex-grow:${String(v)}`); break;
      case "width": own.push(typeof v === "object" ? `width:${Number((v as Read)["share"]) * 100}%` : `width:${px(v)}`); break;
      case "flexBasis": case "flexShrink": own.push(`${kebab(word)}:${String(v)}`); break;
      default: own.push(`${kebab(word)}:${px(v)}`);
    }
    if (own.length) this.rule(`${base}${suffix}{${own.join(";")}}`);
    if (edge.length) this.rule(`${base}${suffix}::after{content:"";position:absolute;inset:0;pointer-events:none;border-radius:inherit;border-style:solid;${first && !("borderWidth" in css) ? "border-width:0;" : ""}${edge.join(";")}}`);
  }

  private color(v: Value): string {
    if (typeof v === "object" && v !== null) { const o = v as Read; return "hue" in o ? this.tokens.hue[o["hue"] as number] ?? "" : `color-mix(in srgb,${this.color(o["color"])} ${Number(o["part"]) * 100}%,transparent)`; }
    return v === "none" ? "transparent" : v === "onHue" ? this.tokens.onHue : `var(--ui-${String(v)})`;
  }
}
const kebab = (word: string) => word.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);
