/**
 * What breaks a rule: a height that the kit sets and that is no multiple of the unit, and a box that says middle and is not there. The kit
 * sets a height where the look of a piece gives it a height in points, from a token or a declared size, or a min-height that holds; a height that comes
 * from text follows the text-box of CSS, from the capitals of the first line to the baseline of the last, as Chrome gives it, and is no
 * size of the kit. Widths follow from the words and the room, as CSS gives them. A page that is shown larger or smaller has lengths that are rounded to a part of a point.
 */
export function offGrid(root, unit) {
  const off = [], slack = Number.isInteger(devicePixelRatio) ? 0.04 : 0.5; let count = 0;
  const points = (v) => /^[1-9][\d.]*px$/.test(v), rules = [...document.styleSheets].flatMap((sheet) => [...sheet.cssRules]).filter((rule) => rule.style);
  const declared = (el, side) => points(el.style[side]) || rules.some((rule) => points(rule.style[side]) && el.matches(rule.selectorText));
  // A min-height sets the height while it holds; a box that its content makes higher has the height of its content.
  const sized = (el, height) => declared(el, "height") || (declared(el, "minHeight") && Math.abs(height - Number.parseFloat(getComputedStyle(el).minHeight)) < 0.5);
  const name = (el) => `${el.dataset.piece} ${(el.textContent ?? "").slice(0, 24)}`;
  for (const el of root.querySelectorAll("[data-piece]")) {
    const css = getComputedStyle(el); if (css.animationName !== "none") continue; // the outline of a turned icon is no size
    const { height } = el.getBoundingClientRect(); count++;
    if (sized(el, height) && Math.abs(height - Math.round(height / unit) * unit) > slack) off.push(`height ${height.toFixed(2)}: ${name(el)}`);
  }
  // What says middle is in the middle: the room before it is the room after it.
  for (const box of root.querySelectorAll("[data-piece=box]")) {
    const css = getComputedStyle(box); if (css.alignItems !== "center" || css.flexDirection !== "row" || css.flexWrap !== "nowrap") continue; const outer = box.getBoundingClientRect();
    for (const child of box.children) { const r = child.getBoundingClientRect(), before = r.top - outer.top - Number.parseFloat(css.paddingTop), after = outer.bottom - Number.parseFloat(css.paddingBottom) - r.bottom; if (before > -0.1 && Math.abs(before - after) > 0.2) off.push(`not in the middle by ${((before - after) / 2).toFixed(2)}: ${name(child)}`); }
  }
  return { count, off };
}
