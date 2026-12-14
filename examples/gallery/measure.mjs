/**
 * What breaks a rule of the grid: a size that is no multiple of the unit, a place that is no whole point after the one before it, a box that says
 * middle and is not there, and a text that is cut or breaks too early. A page that is shown larger or smaller has lengths that are rounded to a part
 * of a point, so places are read from the neighbor and not from the far edge of the page.
 */
export function offGrid(root, unit) {
  const off = [], exact = Number.isInteger(devicePixelRatio); let count = 0;
  const beside = (n, step, size) => Math.abs(n - Math.round(n / step) * step) > (exact ? 0.04 : 0.1 + size * 0.001);
  for (const el of root.querySelectorAll("[data-piece]")) {
    if (getComputedStyle(el).animationName !== "none") continue; // the outline of a turned icon is no place
    const r = el.getBoundingClientRect(), holder = el.parentElement.getBoundingClientRect(), last = el.previousElementSibling?.getBoundingClientRect(); count++;
    const x = last && last.right <= r.left + 0.2 ? r.left - last.right : r.left - holder.left, y = last && last.bottom <= r.top + 0.2 ? r.top - last.bottom : r.top - holder.top;
    const bad = [["x", x, 1, x], ["y", y, 1, y], ["w", r.width, unit, r.width], ["h", r.height, unit, r.height]].filter(([, n, step, size]) => beside(n, step, size));
    if (bad.length) off.push(`${el.dataset.piece} ${bad.map(([name, n]) => `${name}=${n.toFixed(2)}`).join(" ")} ${(el.textContent ?? "").slice(0, 24)}`);
  }
  // What says middle is in the middle: the room before it is the room after it.
  for (const box of root.querySelectorAll("[data-piece=box]")) {
    const css = getComputedStyle(box); if (css.alignItems !== "center" || css.flexDirection !== "row" || css.flexWrap !== "nowrap") continue; const outer = box.getBoundingClientRect();
    for (const child of box.children) { const r = child.getBoundingClientRect(), before = r.top - outer.top - Number.parseFloat(css.paddingTop), after = outer.bottom - Number.parseFloat(css.paddingBottom) - r.bottom; if (before > -0.1 && Math.abs(before - after) > 0.2) off.push(`not in the middle by ${((before - after) / 2).toFixed(2)}: ${child.dataset.piece} ${(child.textContent ?? "").slice(0, 24)}`); }
  }
  // A text that says many lines breaks only when its row is full; a break with room beside it means that its width was measured wrong.
  for (const el of root.querySelectorAll("[data-piece=text]")) { const range = el.ownerDocument.createRange(); range.selectNodeContents(el); const lines = new Set([...range.getClientRects()].map((r) => Math.round(r.top / 4))), own = el.getBoundingClientRect().width, wanted = Number.parseFloat(el.style.width); if (lines.size > 1 && !el.textContent.includes("\n") && !el.childElementCount && own >= wanted - 0.01) off.push(`broken: ${el.textContent.slice(0, 40)}`); }
  return { count, off };
}
