import { inflateSync } from "node:zlib";

/** The pixels of a png of 8 bits with or without alpha, as Chrome writes it. */
export function pixels(file) {
  const width = file.readUInt32BE(16), height = file.readUInt32BE(20), size = { 2: 3, 6: 4 }[file[25]], parts = []; if (file[24] !== 8 || !size) throw new Error("the picture has another form");
  for (let at = 8; at < file.length; ) { const length = file.readUInt32BE(at); if (file.toString("latin1", at + 4, at + 8) === "IDAT") parts.push(file.subarray(at + 8, at + 8 + length)); at += length + 12; }
  const raw = inflateSync(Buffer.concat(parts)), row = width * size, data = Buffer.alloc(row * height);
  for (let y = 0; y < height; y++) {
    const kind = raw[y * (row + 1)], from = y * (row + 1) + 1, to = y * row;
    for (let x = 0; x < row; x++) {
      const a = x >= size ? data[to + x - size] : 0, b = y ? data[to + x - row] : 0, c = x >= size && y ? data[to + x - row - size] : 0, p = a + b - c, pa = Math.abs(p - a), pb = Math.abs(p - b), pc = Math.abs(p - c);
      data[to + x] = raw[from + x] + (kind === 1 ? a : kind === 2 ? b : kind === 3 ? (a + b) >> 1 : kind === 4 ? (pa <= pb && pa <= pc ? a : pb <= pc ? b : c) : 0);
    }
  }
  return { width, height, at: (x, y) => { const i = y * row + x * size; return data[i] * 0.3 + data[i + 1] * 0.59 + data[i + 2] * 0.11; } };
}

/** The first and the last row with ink in a part of a picture that was taken `scale` times as large, in points from the top of the part. */
export function ink(picture, scale, { x, y, width, height }) {
  const left = Math.round(x * scale), right = Math.min(picture.width, Math.round((x + width) * scale)), top = Math.round(y * scale), bottom = Math.min(picture.height, Math.round((y + height) * scale)), seen = new Map();
  for (let j = top; j < bottom; j++) for (let i = left; i < right; i += 2) { const v = Math.round(picture.at(i, j)); seen.set(v, (seen.get(v) ?? 0) + 1); }
  const ground = [...seen].sort((a, b) => b[1] - a[1])[0]?.[0]; let first, last;
  for (let j = top; j < bottom; j++) for (let i = left; i < right; i++) if (Math.abs(picture.at(i, j) - ground) > 45) { first ??= j; last = j; break; }
  return first === undefined ? undefined : [(first - top) / scale, (last + 1 - top) / scale];
}
