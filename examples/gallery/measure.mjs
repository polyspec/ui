/**
 * What breaks a rule: a height that is no multiple of the unit, and a box that says middle and is not there. Widths follow from the words and the
 * room, as CSS gives them. A page that is shown larger or smaller has lengths that are rounded to a part of a point.
 */
export function offGrid(root, unit) {
  const off = [], slack = Number.isInteger(devicePixelRatio) ? 0.04 : 0.5; let count = 0;
  const name = (el) => `${el.dataset.piece} ${(el.textContent ?? "").slice(0, 24)}`;
  for (const el of root.querySelectorAll("[data-piece]")) {
    const css = getComputedStyle(el); if (css.animationName !== "none") continue; // the outline of a turned icon is no size
    const { height } = el.getBoundingClientRect(); count++;
    if (Math.abs(height - Math.round(height / unit) * unit) > slack) off.push(`height ${height.toFixed(2)}: ${name(el)}`);
  }
  // What says middle is in the middle: the room before it is the room after it.
  for (const box of root.querySelectorAll("[data-piece=box]")) {
    const css = getComputedStyle(box); if (css.alignItems !== "center" || css.flexDirection !== "row" || css.flexWrap !== "nowrap") continue; const outer = box.getBoundingClientRect();
    for (const child of box.children) { const r = child.getBoundingClientRect(), before = r.top - outer.top - Number.parseFloat(css.paddingTop), after = outer.bottom - Number.parseFloat(css.paddingBottom) - r.bottom; if (before > -0.1 && Math.abs(before - after) > 0.2) off.push(`not in the middle by ${((before - after) / 2).toFixed(2)}: ${name(child)}`); }
  }
  return { count, off };
}
