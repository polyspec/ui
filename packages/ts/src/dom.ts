import type { Piece, Tokens, Value } from "./contract.ts";

/** What an application gives: its icons, its places, and what happens on a press. */
export type Host = {
  /** The drawing of an icon: a view box and the inside of an svg that uses currentColor. */
  readonly icon: (name: string) => { readonly box: string; readonly svg: string } | undefined;
  readonly view?: (source: string, place: HTMLElement) => void;
};
type Read = { readonly [key: string]: Value };
const px = (v: Value) => (typeof v === "number" ? `${v}px` : String(v));

/** Draws pieces as elements of a document. Every look becomes one class, so equal looks share their rule. */
export class Drawer {
  readonly document: Document; readonly tokens: Tokens; readonly host: Host;
  private readonly sheet: CSSStyleSheet; private readonly classes = new Map<string, string>(); private readonly pen: CanvasRenderingContext2D;
  private readonly prefix: string;
  private readonly texts = new WeakMap<HTMLElement, Piece>();
  private readonly fonts: { readonly [family: string]: string };

  constructor(document: Document, tokens: Tokens, host: Host, fonts: { readonly sans: string; readonly mono: string }) {
    this.document = document; this.tokens = tokens; this.host = host; this.fonts = fonts;
    const pen = document.createElement("canvas").getContext("2d"); if (!pen) throw new Error("the document gives no canvas to measure texts with"); this.pen = pen;
    this.prefix = `ui${document.querySelectorAll("style[data-ui]").length}-`; // another drawer of the document has its own names
    const style = document.createElement("style"); style.dataset["ui"] = ""; document.head.append(style); if (!style.sheet) throw new Error("the document takes no style"); this.sheet = style.sheet;
    const colors = (mode: "light" | "dark") => Object.entries(tokens.color).map(([name, c]) => `--ui-${name}:${c[mode]}`).join(";");
    this.rule(`.ui{${colors("light")};color:var(--ui-text);background:var(--ui-page)}`); this.rule(`.ui[data-mode=dark]{${colors("dark")}}`);
    this.rule(".ui *,.ui{box-sizing:border-box;margin:0}"); this.rule("@keyframes ui-turn{to{transform:rotate(1turn)}}");
  }

  draw(piece: Piece, direction: "row" | "column" = "column"): HTMLElement {
    const content = (piece.content ?? {}) as Read, el = this.element(piece, content);
    el.className = this.className(piece, direction); el.dataset["piece"] = piece.piece;
    const inner = piece.css["flexDirection"] === "column" ? "column" : "row";
    if (piece.piece === "text") { this.texts.set(el, piece); this.width(el, piece); }
    if (["alignItems", "justifyContent"].some((word) => piece.css[word] === "center")) el.dataset["center"] = "";
    if (piece.css["gridTemplateColumns"]) el.dataset["share"] = "columns";
    else if (piece.css["justifyContent"] === "space-between" && (piece.children?.length ?? 0) > 2) el.dataset["share"] = inner === "row" ? "columnGap" : "rowGap";
    else if (piece.css["flexGrow"]) el.dataset["share"] = direction === "row" ? "width" : "height";
    else if (typeof piece.css["width"] === "object") el.dataset["share"] = "width";
    for (const child of piece.children ?? []) el.append(this.draw(child, inner));
    for (const [name, attribute] of [["role", "role"], ["label", "aria-label"], ["checked", content["role"] === "tab" ? "aria-selected" : "aria-checked"]] as const) if (content[name] !== undefined && (name !== "label" || content["role"])) el.setAttribute(attribute, String(content[name]));
    if (content["press"] || content["drag"]) { el.tabIndex = 0; el.dataset["press"] = JSON.stringify(content["press"] ?? content["drag"]); }
    return el;
  }

  /**
   * Rounds the shares of the room down to the grid, from the outside to the inside. It is called after the pieces are in the document and after
   * every change of their room, and when a font has come: a text measured with another font has another width.
   */
  settle(root: HTMLElement) {
    for (const el of root.querySelectorAll<HTMLElement>("[data-piece=text]")) { const piece = this.texts.get(el); if (piece) this.width(el, piece); }
    const unit = this.tokens.unit, texts = [...root.querySelectorAll<HTMLElement>("[data-piece=text]")], all = [...root.querySelectorAll<HTMLElement>("[data-share]")];
    for (const el of texts) el.style.removeProperty("height");
    for (const el of all) for (const word of ["flex", "width", "height", "grid-template-columns", "column-gap", "row-gap", "justify-content"]) el.style.removeProperty(word);
    const upright = (el: HTMLElement) => el.dataset["share"] === "height" || el.dataset["share"] === "rowGap";
    this.settleShares(all.filter((el) => !upright(el)), unit);
    // Widths are settled, so the lines are: a browser loses a part of a point when it halves the room of a line, and a text is as high as its lines.
    for (const [el, height] of texts.map((el) => [el, el.getBoundingClientRect().height] as const)) { const on = Math.round(height / unit) * unit; if (on !== height) el.style.height = `${on}px`; }
    this.settleShares(all.filter(upright), unit);
    this.settleCenters(root);
  }

  private settleShares(shares: readonly HTMLElement[], unit: number) {
    for (const el of shares) {
      if (el.dataset["share"] === "columns") {
        const columns = getComputedStyle(el).gridTemplateColumns.split(" "), width = Number.parseFloat(columns[0] ?? "");
        if (Number.isFinite(width)) el.style.gridTemplateColumns = `repeat(${columns.length},${down(width, unit)}px)`;
        continue;
      }
      if (el.dataset["share"] === "columnGap" || el.dataset["share"] === "rowGap") {
        const row = el.dataset["share"] === "columnGap", [a, b] = [...el.children].map((child) => child.getBoundingClientRect()); if (!a || !b) continue;
        const gap = row ? b.left - a.right : b.top - a.bottom, on = down(gap, unit); if (gap - on > 0.001) { el.style[el.dataset["share"]] = `${on}px`; el.style.justifyContent = "flex-start"; }
        continue;
      }
      const side = el.dataset["share"] === "height" ? "height" : "width", room = el.getBoundingClientRect()[side], on = down(room, unit);
      if (room - on > 0.001) { el.style.flex = `0 0 ${on}px`; el.style[side] = `${on}px`; }
    }
  }

  /** The room before a child in the middle is a share too: it is rounded down to the grid. */
  private settleCenters(root: HTMLElement) {
    const unit = this.tokens.unit, boxes = [...root.querySelectorAll<HTMLElement>("[data-center]")], children = (box: HTMLElement) => [...box.children].filter((child) => child instanceof HTMLElement);
    for (const box of boxes) for (const child of children(box)) child.style.removeProperty("translate");
    for (const box of boxes) {
      const { left, top } = box.getBoundingClientRect();
      const moves = children(box).map((child) => { const r = child.getBoundingClientRect(), x = r.left - left, y = r.top - top; return [child, down(x, unit) - x, down(y, unit) - y] as const; });
      for (const [child, x, y] of moves) if (x < -0.001 || y < -0.001) child.style.translate = `${x}px ${y}px`;
    }
  }

  private element(piece: Piece, content: Read): HTMLElement {
    const make = (tag: string) => this.document.createElement(tag);
    switch (piece.piece) {
      case "text": { const el = make("div"); if (Array.isArray(content["runs"])) for (const run of content["runs"] as readonly Read[]) { const part = make("span"); part.textContent = String(run["text"] ?? ""); part.style.lineHeight = "0"; part.className = this.className({ piece: "text", css: { ...(run["strong"] ? { fontWeight: "strong" } : {}), ...(run["code"] ? { fontFamily: "mono", background: "sunken" } : {}), ...(run["url"] ? { color: "accent" } : {}) } }, "row"); el.append(part); } else el.textContent = String(content["text"] ?? ""); return el; }
      case "icon": {
        const el = make("div"), name = String(content["icon"] ?? ""), icon = this.host.icon(name); if (!icon) throw new Error(`the application has no icon ${name}`);
        const svg = this.document.createElementNS("http://www.w3.org/2000/svg", "svg"); svg.setAttribute("viewBox", icon.box); svg.setAttribute("width", "100%"); svg.setAttribute("height", "100%"); svg.style.display = "block"; svg.innerHTML = icon.svg; el.append(svg); return el;
      }
      case "field": {
        const many = typeof content["rows"] === "number" && content["rows"] > 1, el = make(many ? "textarea" : "input") as HTMLInputElement & HTMLTextAreaElement;
        el.value = content["text"] === undefined ? "" : String(content["text"]); el.placeholder = String(content["placeholder"] ?? ""); if (many) el.rows = content["rows"] as number; else { el.type = content["secret"] ? "password" : "text"; el.size = 1; }
        if (content["name"]) el.setAttribute("aria-label", String(content["name"])); return el;
      }
      case "image": { const el = make("img") as HTMLImageElement; el.src = String(content["image"] ?? ""); el.alt = String(content["label"] ?? ""); return el; }
      case "view": { const el = make("div"); this.host.view?.(String(content["view"] ?? ""), el); return el; }
      default: return make("div");
    }
  }

  /** A text takes the next step of the grid over its own width, and gives room back when its line has less. */
  private width(el: HTMLElement, piece: Piece) {
    const style = (css: { readonly [word: string]: Value }) => { const [size] = this.tokens.text[String(css["textStyle"] ?? "body")] ?? [12]; return `${this.tokens.weight[String(css["fontWeight"] ?? "regular")]} ${size}px ${this.fonts[String(css["fontFamily"] ?? "sans")]}`; };
    const parts = el.childElementCount ? (piece.content?.["runs"] as readonly Read[]).map((r) => [String(r["text"] ?? ""), style({ ...piece.css, ...(r["strong"] ? { fontWeight: "strong" } : {}), ...(r["code"] ? { fontFamily: "mono" } : {}) })]) : null;
    let widest = 0;
    if (parts) { for (const [words, font] of parts) { this.pen.font = font ?? ""; widest += this.pen.measureText(words ?? "").width; } }
    else { this.pen.font = style(piece.css); for (const line of (el.textContent ?? "").split("\n")) widest = Math.max(widest, this.pen.measureText(line).width); }
    el.style.width = `${Math.ceil(widest / this.tokens.unit - 0.001) * this.tokens.unit}px`;
  }

  private rule(text: string) { this.sheet.insertRule(text, this.sheet.cssRules.length); }

  private className(piece: Piece, direction: "row" | "column") {
    const key = JSON.stringify([piece.piece, piece.css, piece.states, direction]); let name = this.classes.get(key);
    if (!name) {
      name = `${this.prefix}${this.classes.size.toString(36)}`; this.classes.set(key, name); const base = `.ui .${name}`;
      for (const [suffix, css] of [["", piece.css], [":hover", piece.states?.hover], [":focus-within", piece.states?.focus]] as const) if (css) this.rules(base, suffix, css, piece, suffix === "");
    }
    return name;
  }

  private rules(base: string, suffix: string, css: { readonly [word: string]: Value }, piece: Piece, first: boolean) {
    const own: string[] = [], edge: string[] = [];
    if (first) {
      if (piece.piece === "box") own.push(`display:${css["display"] ?? "flex"}`, "position:relative");
      if (piece.piece === "field") own.push("border:0", "outline:0", "background:none", "resize:none", "width:40px");
      if (piece.piece === "text") own.push("max-width:100%", "overflow-wrap:anywhere");
      if (piece.piece === "icon") own.push("flex-shrink:0");
    }
    for (const [word, v] of Object.entries(css)) switch (word) {
      case "display": break;
      case "textStyle": { const [size, line] = this.tokens.text[String(v)] ?? []; own.push(`font-size:${size}px`, `line-height:${line}px`); if (piece.piece !== "box") {
          // The baseline is at a whole point: without it a browser cuts the part of a point off, always in one direction.
          const baseline = `round((${line}px + 1cap) / 2,1px)`; own.push("text-box:trim-both cap alphabetic", `${piece.piece === "field" && !((piece.content?.["rows"] as number) > 1) ? "height" : "min-height"}:${line}px`, `padding-block:calc(${baseline} - 1cap) calc(${line}px - ${baseline})`);
        } if (!("fontFamily" in css)) own.push(`font-family:${this.fonts["sans"]}`); break; }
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
      case "divide": this.rule(`${base}>*+*::before{content:"";position:absolute;pointer-events:none;${css["flexDirection"] === "row" ? "left:0;top:0;bottom:0;width:1px" : "left:0;right:0;top:0;height:1px"};background:${this.color(v)}}`); this.rule(`${base}>*{position:relative}`); break;
      case "size": own.push(`width:${px(v)}`, `height:${px(v)}`); break;
      case "padding": case "inset": own.push(`${word}:${(v as readonly number[]).map(px).join(" ")}`); break;
      case "gridTemplateColumns": own.push(`grid-template-columns:repeat(auto-fill,minmax(min(100%,${px((v as Read)["repeat"])}),1fr))`); break;
      case "anchor": break;
      case "flexGrow": if (typeof v === "object") own.push(`flex-grow:${Number((v as Read)["share"])}`, "flex-basis:0", "flex-shrink:1", "min-width:0"); else own.push(`flex-grow:${String(v)}`); break;
      case "width": own.push(typeof v === "object" ? `width:${Number((v as Read)["share"]) * 100}%` : `width:${px(v)}`); break;
      case "flexBasis": case "flexShrink": case "opacity": own.push(`${kebab(word)}:${String(v)}`); break;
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
/** The multiple of the unit at or under n; a thousandth of a point is an error of the measurement and not a length. */
const down = (n: number, unit: number) => Math.floor((n + 0.001) / unit) * unit;
const kebab = (word: string) => word.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);
