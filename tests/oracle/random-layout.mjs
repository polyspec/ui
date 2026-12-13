// Trees from a seed, with the properties that components use together. Writes fixtures: node random-layout.mjs <from> <count> <file>.
import {writeFileSync} from 'node:fs'; import {rng} from './random.mjs';
const [from, count, file] = [+process.argv[2], +process.argv[3], process.argv[4]];
function tree(seed) {
  const r = rng(seed), int = n => Math.floor(r() * n), pick = a => a[int(a.length)], chance = p => r() < p;
  const px = (max = 60) => `${int(max) + 1}px`, size = () => (chance(.75) ? px(160) : `${pick([10, 25, 50, 100])}%`), word = () => 'X'.repeat(1 + int(7));
  const box = (depth, parent) => {
    const s = {}, text = depth > 0 && chance(depth > 2 ? .6 : .25), display = text ? pick(['flex', 'block']) : pick(process.env.GRID ? ['flex', 'block', 'grid', 'grid', 'grid'] : ['flex', 'flex', 'flex', 'block', 'grid']); s.display = display;
    if (!depth) { s.width = `${80 + int(400)}px`; if (chance(.7)) s.height = `${60 + int(300)}px`; } else { if (chance(.3)) s.width = size(); if (chance(.25)) s.height = size(); } if (chance(.12)) s['min-width'] = px(); if (chance(.12)) s['min-height'] = px(); if (chance(.12)) s['max-width'] = px(200); if (chance(.1)) s['max-height'] = px(200);
    for (const p of ['padding', 'margin', 'border']) for (const side of ['top', 'right', 'bottom', 'left']) if (chance(.12)) { if (p === 'border') { s[`border-${side}`] = `${1 + int(4)}px solid`; } else s[`${p}-${side}`] = p === 'margin' && chance(.15) ? 'auto' : p === 'margin' && chance(.1) ? `-${px(8)}` : px(20); }
    if (chance(.08)) s.overflow = 'hidden';
    if (display === 'flex') { if (chance(.45)) s['flex-direction'] = pick(['column', 'column', 'row-reverse', 'column-reverse']); if (chance(.25)) s['flex-wrap'] = pick(['wrap', 'wrap', 'wrap-reverse']); }
    if (display === 'grid') { const track = () => pick(['auto', '1fr', '2fr', px(80), 'minmax(0px, 1fr)', `minmax(${px(40)}, 1fr)`, 'min-content', 'max-content', `minmax(auto, ${px(90)})`, `fit-content(${px(90)})`]); s['grid-template-columns'] = chance(.15) ? `repeat(auto-fill, ${px(60)})` : Array.from({length: 1 + int(3)}, track).join(' '); if (chance(.4)) s['grid-template-rows'] = Array.from({length: 1 + int(3)}, track).join(' '); if (chance(.15)) s['grid-auto-flow'] = pick(['column', 'row dense']); if (chance(.2)) s['justify-items'] = pick(['start', 'center', 'end', 'stretch']); }
    if (display !== 'block') { if (chance(.4)) s['align-items'] = pick(['flex-start', 'center', 'flex-end', 'stretch', 'baseline', 'start', 'end']); if (chance(.35)) s['justify-content'] = pick(['flex-start', 'center', 'flex-end', 'space-between', 'space-around', 'space-evenly']); if (chance(.15)) s['align-content'] = pick(['flex-start', 'center', 'flex-end', 'space-between', 'space-around', 'stretch']); if (chance(.4)) s['row-gap'] = px(15); if (chance(.4)) s['column-gap'] = px(15); }
    if (parent === 'flex') { if (chance(.3)) s['flex-grow'] = pick([1, 1, 2, .5]); if (chance(.25)) s['flex-shrink'] = pick([0, 0, 2]); if (chance(.2)) s['flex-basis'] = pick(['0px', '0%', px(100), '50%', 'auto']); }
    if (parent === 'grid') { if (chance(.2)) s['grid-column-start'] = pick(['1', '2', 'span 2', '-1']); if (chance(.15)) s['grid-column-end'] = pick(['span 2', '-1', '3']); if (chance(.12)) s['grid-row-start'] = pick(['1', '2', 'span 2']); if (chance(.15)) s['justify-self'] = pick(['start', 'center', 'end']); }
    if (parent && parent !== 'block' && chance(.15)) s['align-self'] = pick(['flex-start', 'center', 'flex-end', 'stretch', 'baseline']);
    if (parent && chance(.06)) { s.position = 'absolute'; for (const side of ['top', 'right', 'bottom', 'left']) if (chance(.4)) s[side] = px(30); }
    if (process.env.GRID) {
      const track = () => pick(['auto', 'auto', '1fr', '2fr', '0.3fr', px(40), '10%', 'min-content', 'max-content', `minmax(${px(20)}, auto)`, `minmax(min-content, ${px(60)})`, `minmax(auto, 1fr)`, `fit-content(${px(60)})`]), some = n => Array.from({length: 1 + int(n)}, track).join(' ');
      const times = () => pick([2, 3, 5, 40, 'auto-fill', 'auto-fit']), part = () => { const n = times(); return `repeat(${n}, ${isNaN(n) ? pick([px(50), '20%', `${px(30)} ${px(30)}`, `minmax(${px(50)}, 1fr)`, `minmax(10px, ${px(50)})`]) : some(3)})`; };
      const line = () => pick(['1', '2', '3', '5', '-1', '-2', '-4', '30', 'span 2', 'span 3', 'span 4', 'span 12']);
      if (display === 'grid') { for (const a of ['columns', 'rows']) { if (chance(.6)) s[`grid-template-${a}`] = [chance(.3) ? some(2) : '', chance(.7) ? part() : some(3), chance(.3) ? some(2) : ''].join(' ').trim(); if (chance(.3)) s[`grid-auto-${a}`] = some(3); } if (chance(.4)) s['grid-auto-flow'] = pick(['row', 'column', 'row dense', 'column dense']); }
      if (parent === 'grid') for (const n of ['grid-column-start', 'grid-column-end', 'grid-row-start', 'grid-row-end']) if (chance(.25)) s[n] = line();
    }
    if (process.env.RATIO && chance(.08)) s['aspect-ratio'] = pick(['1', '2', '0.5']);
    const inner = text ? Array.from({length: 1 + int(5)}, word).join('&#8203;') : depth < 4 ? Array.from({length: int(depth ? 4 : 5)}, () => box(depth + 1, display)).join('') : '';
    return `<div${depth ? '' : ' id="test-root"'} style="${Object.entries(s).map(([k, v]) => `${k}: ${v};`).join(' ')}">${inner}</div>`;
  };
  return box(0);
}
writeFileSync(file, JSON.stringify(Object.fromEntries(Array.from({length: count}, (_, i) => [`seed_${from + i}`, tree(from + i)]))));
