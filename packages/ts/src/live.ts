import { type Act, type Key, type Keyed, action, before, beside, drag, dragged, first, keyed, layers, leave, leaves, lift, onward, options, press, reveal, scrolls, stands, steps, takes, written } from "./act.ts";
import type { Element as Part, Piece } from "./contract.ts";
import type { Drawer } from "./dom.ts";
import type { Expander } from "./expand.ts";

/** The element at a place of the screen, as a piece names it. */
export function find(screen: Part, at: string): Part | undefined {
  let found: Part | undefined;
  const walk = (v: unknown, here: string) => {
    if (found || typeof v !== "object" || v === null) return;
    const part = v as Part; here = part.id ?? here; if (here === at) { found = part; return; }
    for (const [name, p] of Object.entries(part.props ?? {})) if (Array.isArray(p)) p.forEach((c, i) => { if (c && typeof c === "object" && "component" in c) walk(c, `${here}/${name}/${i}`); }); else if (p && typeof p === "object" && "component" in p) walk(p, `${here}/${name}`);
  };
  walk(screen, ""); return found;
}

/** A screen that a person uses: it draws what the application shows, and tells what is done to it. */
export class Live {
  private page: HTMLElement | undefined; private screen: Part = { component: "Row" }; private opened: string | undefined;
  /** The layers now, and what took the keys before each. */
  private open: { at: string; back: Element | null }[] = [];
  /** The press began beside the layer on top, so it only leaves that layer. */
  private away = false; private pressed: HTMLElement | undefined;
  /** What takes the keys is shown: a key brought them there, or it is a field. */
  private seen = false; private last: EventTarget | null = null; private giving: boolean | undefined;
  private drag: { el: HTMLElement; start: [number, number]; value: number } | undefined;

  /** The stops before the place where the keys were, while nothing takes them. */
  private lost: HTMLElement[] | undefined;

  private readonly end: AbortController;

  readonly root: HTMLElement; private readonly x: Expander; private readonly drawer: Drawer; private readonly act: (act: Act) => void; private readonly part: boolean; private readonly shown: () => void;
  /** A part stands in a page that the application draws, which has the keys beside it. `shown` hears of every time that the screen was drawn, also by what a person opened. */
  constructor(root: HTMLElement, x: Expander, drawer: Drawer, act: (act: Act) => void, { part = false, shown = () => {} }: { readonly part?: boolean; readonly shown?: () => void } = {}) {
    this.root = root; this.x = x; this.drawer = drawer; this.act = act; this.part = part; this.shown = shown; root.toggleAttribute("data-part", part);
    this.end = new (root.ownerDocument.defaultView as Window & typeof globalThis).AbortController(); const on = { signal: this.end.signal }; // of the window of the page, which may be another one
    root.addEventListener("click", (e) => this.click(e), on); root.ownerDocument.addEventListener("keydown", (e) => { if ((!part && e.target === root.ownerDocument.body || root.contains(e.target as Node)) && this.key({ key: e.key, shift: e.shiftKey }, e)) e.preventDefault(); }, on);
    root.addEventListener("beforeinput", (e) => this.reveal(e.target as HTMLElement), on); // before the browser brings the caret by another way
    root.addEventListener("input", (e) => { const el = e.target as HTMLInputElement, p = this.drawer.piece(el); if (p?.piece === "field") this.drawer.writing = el; if (p?.piece === "field" && !p.content?.["number"]) this.act({ at: p.at, set: p.content?.["set"] as string, to: el.value }); }, on);
    root.addEventListener("focusout", (e) => { if (!e.relatedTarget) this.mark(false); this.write(e.target as HTMLInputElement); }, on);
    root.addEventListener("pointerdown", (e) => {
      this.lost = undefined;
      this.pressed = e.target as HTMLElement; this.away = e.button === 0 && this.beside(e.target); if (this.away) { this.leave(); return; }
      const el = this.taker(e.target), p = this.drawer.piece(el ?? null); if (e.button !== 0 || !el || !p?.content?.["drag"]) return;
      const value = (p.content["drag"] as { value?: unknown }).value; this.drag = { el, start: [e.clientX, e.clientY], value: typeof value === "number" ? value : 0 }; el.setPointerCapture(e.pointerId); this.pull(e);
    }, on);
    root.addEventListener("mousedown", (e) => { if (this.away) e.preventDefault(); }, on); // a press beside the layer on top only leaves it
    root.addEventListener("focusin", (e) => { if (e.target !== root) { this.lost = undefined; root.removeAttribute("tabindex"); } this.mark(this.drawer.piece(e.target as Element)?.piece === "field" || (this.giving ?? (this.seen && e.target === this.last))); this.last = e.target; }, on);
    root.addEventListener("scroll", (e) => {
      const el = e.target as HTMLElement, p = this.drawer.piece(el); if (p && p.piece !== "field" && !scrolls(p).includes(true)) el.scrollLeft = el.scrollTop = 0; // a browser moves what only cuts off, to show a caret
      this.place();
    }, { ...on, capture: true });
    if (part) this.around(root.ownerDocument, on);
    root.addEventListener("pointermove", (e) => this.pull(e), on); root.addEventListener("pointerup", (e) => this.pull(e, "end"), on); root.addEventListener("pointercancel", (e) => this.pull(e, "cancel"), on);
  }

  /** A press beside the layers of a part leaves the one on top and does nothing else, and they stay beside what opened them. */
  private around(document: Document, on: { readonly signal: AbortSignal }) {
    let left = false; const outside = (e: Event) => !this.root.contains(e.target as Node);
    document.addEventListener("pointerdown", (e) => { left = e.button === 0 && outside(e) && layers(this.now()).length > 1; if (left) { e.stopPropagation(); this.leave(); } }, { ...on, capture: true });
    for (const kind of ["mousedown", "click"]) document.addEventListener(kind, (e) => { if (left && outside(e)) { e.stopPropagation(); e.preventDefault(); } }, { ...on, capture: true });
    document.addEventListener("scroll", (e) => { if (outside(e)) this.place(); }, { ...on, capture: true }); document.defaultView?.addEventListener("resize", () => this.place(), on);
  }

  /** Shows a screen. What takes the keys, the words that are being written and the places of scrolling stay. */
  show(screen: Part) {
    this.screen = screen; const page = lift(this.x.expand(screen));
    if (this.opened !== undefined) {
      const opener = this.all(page).find((p) => p.at === this.opened && (p.content?.["press"] as { open?: string } | undefined)?.open), box = opener && this.elements().find((el) => { const p = this.drawer.piece(el); return p?.at === this.opened && p?.content?.["role"] === "combobox"; });
      const part = find(screen, this.opened); if (opener && part) page.children?.push(options(this.x, opener, part, box?.getBoundingClientRect().width ?? 0)); else this.opened = undefined;
    }
    const focus = this.root.ownerDocument.activeElement, { seen } = this, had = this.page?.contains(focus) ? this.drawer.piece(focus) : undefined, top = this.page && layers(this.now()).at(-1);
    const past = top && had && stands(top, had) ? before(top, had).map((p) => this.element(p) as HTMLElement) : undefined;
    if (this.page) this.page = this.drawer.change(this.page, page); else { this.page = this.drawer.draw(page); this.root.append(this.page); }
    this.place(); this.layer(page, focus, seen); if (past) this.keep(past); this.shown();
  }

  /** The screen keeps the keys when what had them is gone or takes them no more. */
  private keep(past: HTMLElement[]) {
    const now = this.root.ownerDocument.activeElement, p = this.page?.contains(now) ? this.drawer.piece(now) : undefined; if (p && takes(p)) return;
    this.drawer.writing = undefined; this.root.tabIndex = -1; this.root.focus({ preventScroll: true }); this.mark(false); this.lost = past;
  }

  /** A Tab from where the keys were. Beyond the last stop of a part the browser goes on from its end. */
  private onward(shift: boolean): boolean {
    const all = layers(this.now()), top = all.at(-1) as Piece, from = this.lost?.map((el) => (this.page?.contains(el) ? this.drawer.piece(el) : undefined)).findLast((p) => stands(top, p)), to = onward(top, from, shift);
    if (to) { this.take(this.element(to), true); return true; }
    if (!this.part || all.length > 1) return false;
    if (!shift) { const end = this.root.ownerDocument.createElement("div"); end.tabIndex = -1; end.style.position = "absolute"; this.root.append(end); end.addEventListener("focusout", () => end.remove()); end.focus({ preventScroll: true }); }
    return false;
  }

  /** The page is about to move the root, by which a browser closes what stands over the window and drops the keys. What it gives is called after the move and puts both back. */
  moves(): () => void {
    const { activeElement: had } = this.root.ownerDocument, here = this.root.contains(had), { seen } = this;
    return () => {
      for (const el of this.page ? [...this.page.children].slice(1) : []) el.removeAttribute("popover");
      this.place(); if (!here || this.root.contains(this.root.ownerDocument.activeElement)) return;
      const p = this.page?.contains(had) ? this.drawer.piece(had) : undefined;
      if (p && takes(p)) this.take(had as HTMLElement, seen); else if (this.lost) this.keep(this.lost);
    };
  }

  /** Takes the screen away. */
  close() { this.end.abort(); this.page?.remove(); this.page = undefined; }

  private elements() { return this.page ? [this.page, ...this.page.querySelectorAll<HTMLElement>("[data-piece]")] : []; }
  private all(p: Piece): Piece[] { return [p, ...(p.children ?? []).flatMap((c) => this.all(c))]; }
  private element(p: Piece | undefined) { return p && this.elements().find((el) => this.drawer.piece(el) === p); }
  private now() { return this.drawer.piece(this.page ?? null) as Piece; }

  /** Puts every layer that has an anchor beside it. */
  place() {
    if (!this.page) return; const { x: left, y: top, width, height } = this.page.getBoundingClientRect(), elements = this.elements(), { clientWidth, clientHeight } = this.root.ownerDocument.documentElement;
    for (const el of [...this.page.children].slice(1) as HTMLElement[]) {
      if (this.part && el.popover !== "manual") { el.popover = "manual"; el.showPopover(); } // over everything in the window
      const name = this.drawer.piece(el)?.css["anchor"]; if (name === "page") continue;
      el.style.left = el.style.top = "0";
      const anchor = elements.find((a) => this.drawer.piece(a)?.at === name)?.getBoundingClientRect(), [x, y] = beside(anchor ? [anchor.x, anchor.y, anchor.width, anchor.height] : [left, top, 0, 0], [el.offsetWidth, el.offsetHeight], this.part ? [0, 0, clientWidth, clientHeight] : [left, top, width, height], this.x.tokens.layer);
      el.style.translate = this.part ? `${x}px ${y}px` : `${x - left}px ${y - top}px`;
    }
  }

  /** The keys go to a layer that opens, and back to where they were when it goes. */
  private layer(page: Piece, focus: Element | null, seen: boolean) {
    const now = layers(page).slice(1), known = this.open;
    const gone = known.filter((o) => !now.some((p) => p.at === o.at)); this.open = known.filter((o) => !gone.includes(o));
    for (const p of now) if (!this.open.some((o) => o.at === p.at)) { this.open.push({ at: p.at, back: focus }); this.take(this.element(first(p)), seen); }
    const back = gone[0]?.back; if (back && !this.page?.contains(this.root.ownerDocument.activeElement) && this.page?.contains(back)) this.take(back as HTMLElement, seen);
  }

  private take(el: HTMLElement | undefined, seen: boolean) {
    if (!el) return; this.giving = seen; el.focus({ preventScroll: true }); this.giving = undefined; this.reveal(el);
  }

  /** Scrolls until an element is seen. */
  private reveal(el: HTMLElement) {
    for (let holder = el.parentElement; holder && holder !== this.root; holder = holder.parentElement) {
      const [x, y] = scrolls(this.drawer.piece(holder)); if (!x && !y) continue; const a = el.getBoundingClientRect(), b = holder.getBoundingClientRect();
      if (x) holder.scrollLeft = Math.round(holder.scrollLeft + reveal(a.x, a.width, b.x, b.width)); if (y) holder.scrollTop = Math.round(holder.scrollTop + reveal(a.y, a.height, b.y, b.height));
    }
    this.place();
  }

  private mark(seen: boolean) { this.seen = seen; this.root.toggleAttribute("data-seen", seen); }

  private taker(target: EventTarget | null): HTMLElement | undefined {
    for (let el = (target as HTMLElement | null)?.closest<HTMLElement>("[data-piece]"); el; el = el.parentElement?.closest<HTMLElement>("[data-piece]")) { const p = this.drawer.piece(el); if (p && (takes(p) || p.content?.["disabled"])) return el; }
    return undefined;
  }

  /** Whether a place is beside the layer on top. */
  private beside(target: EventTarget | null) { const all = layers(this.now()); return all.length > 1 && !this.element(all.at(-1))?.contains(target as Node); }

  private click(e: MouseEvent) {
    if (this.away) return;
    const p = this.drawer.piece(this.taker(e.target) ?? null); if (p) this.run(press(p));
  }

  private leave(act = leave(layers(this.now()).at(-1) as Piece)) { if (this.opened !== undefined) { this.opened = undefined; this.show(this.screen); } else if (act) this.act(act); }

  private run({ act, open, focus, leave }: Keyed) {
    if (focus) this.take(this.element(focus), true);
    if (leave) { this.leave(act); return; }
    if (open) { this.opened = open.at; this.show(this.screen); return; }
    if (!act) return;
    if (this.opened !== undefined) { this.opened = undefined; this.show(this.screen); }
    this.act(act);
  }

  private key(key: Key, e: KeyboardEvent): boolean {
    const el = (e.target as HTMLElement).closest<HTMLElement>("[data-piece]"), p = this.drawer.piece(el); if (e.isComposing || p?.piece === "view") return false;
    if (p && takes(p)) this.mark(true);
    if (key.key === "Enter" && p?.piece === "field") this.write(el as HTMLInputElement);
    if (key.key === "Tab" && this.lost && e.target === this.root) { if (this.onward(key.shift === true)) return true; if (this.part && layers(this.now()).length === 1) return false; }
    else if (this.part && leaves(this.now(), p, key)) return false;
    const done = keyed(this.now(), p && takes(p) ? this.drawer.piece(el) : undefined, key, this.x.tokens.move.arrow); if (done) { this.run(done); return true; }
    const page = key.key.startsWith("Page"); return (p?.piece !== "field" || page) && (this.wander(key.key) || page || key.key === " "); // a browser would scroll by itself
  }

  /** Scrolls by a key what holds the piece with the keys, or else the last place of a press. */
  private wander(key: string): boolean {
    const here = this.drawer.piece(this.root.ownerDocument.activeElement) ? this.root.ownerDocument.activeElement as HTMLElement : this.pressed;
    for (let el = here?.closest<HTMLElement>("[data-piece]"); el; el = el.parentElement?.closest<HTMLElement>("[data-piece]")) {
      const [across, down] = scrolls(this.drawer.piece(el)), [x, y] = steps(key, el.clientHeight, this.x.tokens.move.scroll), was = el.scrollLeft + el.scrollTop;
      if (across) el.scrollLeft += x; if (down) el.scrollTop += y; if (el.scrollLeft + el.scrollTop !== was) return true;
    }
    return false;
  }

  /** Writing ends: a field of a number writes, and every field shows its value again. */
  private write(el: HTMLInputElement) {
    const p = this.drawer.piece(el); if (p?.piece !== "field" || this.drawer.writing !== el) return; this.drawer.writing = undefined;
    const text = String(p.content?.["text"] ?? ""), act = p.content?.["number"] && el.value !== text ? written(p, el.value) : undefined, done = action(p, "done"); el.value = text; if (act) this.act(act); if (done) this.act(done);
  }

  /** A drag goes on, ends where the pointer is released, or gives the value at its start back. */
  private pull(e: PointerEvent, how?: "end" | "cancel") {
    if (!this.drag) return; const { el, start, value } = this.drag, p = this.drawer.piece(el); if (how) this.drag = undefined; if (!p?.content?.["drag"]) return;
    const { x, width } = el.getBoundingClientRect(), knob = el.children[1]?.getBoundingClientRect().width ?? 0, to = how === "cancel" ? value : dragged(p, { x, w: width }, knob, start, [e.clientX, e.clientY], value);
    const act = how === "end" ? drag(p, to, value) : drag(p, to, (p.content["drag"] as { value?: unknown }).value, true); if (act) this.act(act);
  }
}
