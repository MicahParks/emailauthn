// A QR code encoder for what an authenticator app scans: byte mode, error correction level M, versions
// 1 to 20 (666 bytes). Written here so the key of a TOTP enrollment never leaves the page for an image.

/** Level M, by version: the error correction codewords of each block, and the number of blocks. */
const blocks: readonly (readonly [codewords: number, count: number])[] = [
  [10, 1],
  [16, 1],
  [26, 1],
  [18, 2],
  [24, 2],
  [16, 4],
  [18, 4],
  [22, 4],
  [22, 5],
  [26, 5],
  [30, 5],
  [22, 8],
  [22, 9],
  [24, 9],
  [24, 10],
  [28, 10],
  [28, 11],
  [26, 13],
  [26, 14],
  [26, 16],
];

const exp = new Uint8Array(510);
const log = new Uint8Array(256);
for (let power = 0, value = 1; power < 255; power++) {
  exp[power] = exp[power + 255] = value;
  log[value] = power;
  value = value & 0x80 ? ((value << 1) ^ 0x11d) & 0xff : value << 1;
}

function multiply(a: number, b: number): number {
  return a === 0 || b === 0 ? 0 : exp[log[a]! + log[b]!]!;
}

/** The Reed–Solomon generator polynomial of a degree, highest power first without its leading 1. */
function generator(degree: number): number[] {
  const terms = Array<number>(degree).fill(0);
  terms[degree - 1] = 1;
  let root = 1;
  for (let round = 0; round < degree; round++) {
    for (let at = 0; at < degree; at++) {
      terms[at] = multiply(terms[at]!, root) ^ (terms[at + 1] ?? 0);
    }
    root = multiply(root, 2);
  }
  return terms;
}

function correction(data: readonly number[], divisor: readonly number[]): number[] {
  const rest = divisor.map(() => 0);
  for (const byte of data) {
    const factor = byte ^ rest.shift()!;
    rest.push(0);
    divisor.forEach((term, at) => {
      rest[at]! ^= multiply(term, factor);
    });
  }
  return rest;
}

/** The modules of a version that carry codewords: everything but the function patterns. */
function capacityBits(version: number): number {
  let bits = (16 * version + 128) * version + 64;
  if (version >= 2) {
    const patterns = Math.floor(version / 7) + 2;
    bits -= (25 * patterns - 10) * patterns - 55;
    if (version >= 7) bits -= 36;
  }
  return bits;
}

function alignmentCenters(version: number, size: number): number[] {
  if (version === 1) return [];
  const count = Math.floor(version / 7) + 2;
  const step = Math.ceil((version * 4 + 4) / (count * 2 - 2)) * 2;
  const centers = [6];
  for (let at = size - 7; centers.length < count; at -= step) centers.splice(1, 0, at);
  return centers;
}

function codewords(text: string): { version: number; bytes: number[] } | null {
  const data = new TextEncoder().encode(text);
  for (let version = 1; version <= blocks.length; version++) {
    const [perBlock, count] = blocks[version - 1]!;
    const total = Math.floor(capacityBits(version) / 8);
    const room = total - perBlock * count;
    const lengthBits = version < 10 ? 8 : 16;
    if (4 + lengthBits + data.length * 8 > room * 8) continue;

    const bits: number[] = [];
    const push = (value: number, width: number) => {
      for (let bit = width - 1; bit >= 0; bit--) bits.push((value >>> bit) & 1);
    };
    push(0b0100, 4);
    push(data.length, lengthBits);
    for (const byte of data) push(byte, 8);
    push(0, Math.min(4, room * 8 - bits.length));
    push(0, (8 - (bits.length % 8)) % 8);
    for (let pad = 0xec; bits.length < room * 8; pad ^= 0xec ^ 0x11) push(pad, 8);
    const packed: number[] = [];
    for (let at = 0; at < bits.length; at += 8) {
      packed.push(bits.slice(at, at + 8).reduce((byte, bit) => (byte << 1) | bit, 0));
    }

    const short = Math.floor(total / count) - perBlock;
    const longFrom = count - (total % count);
    const divisor = generator(perBlock);
    const parts: { data: number[]; correction: number[] }[] = [];
    for (let block = 0, at = 0; block < count; block++) {
      const length = short + (block < longFrom ? 0 : 1);
      const part = packed.slice(at, at + length);
      parts.push({ data: part, correction: correction(part, divisor) });
      at += length;
    }
    const bytes: number[] = [];
    for (let at = 0; at <= short; at++) {
      for (const part of parts) if (at < part.data.length) bytes.push(part.data[at]!);
    }
    for (let at = 0; at < perBlock; at++) for (const part of parts) bytes.push(part.correction[at]!);
    return { version, bytes };
  }
  return null;
}

const masks: readonly ((x: number, y: number) => boolean)[] = [
  (x, y) => (x + y) % 2 === 0,
  (_, y) => y % 2 === 0,
  (x) => x % 3 === 0,
  (x, y) => (x + y) % 3 === 0,
  (x, y) => (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0,
  (x, y) => ((x * y) % 2) + ((x * y) % 3) === 0,
  (x, y) => (((x * y) % 2) + ((x * y) % 3)) % 2 === 0,
  (x, y) => (((x + y) % 2) + ((x * y) % 3)) % 2 === 0,
];

/** How hard a symbol is to read, by the standard's four rules: the mask with the lowest score is drawn. */
function penalty(modules: readonly boolean[][]): number {
  const size = modules.length;
  let score = 0;
  let dark = 0;
  const lines = [...modules, ...modules.map((_, x) => modules.map((row) => row[x]!))];
  for (const line of lines) {
    let run = 1;
    for (let at = 1; at <= size; at++) {
      if (at < size && line[at] === line[at - 1]) {
        run++;
        continue;
      }
      if (run >= 5) score += run - 2;
      run = 1;
    }
    const drawn = line.map((module) => (module ? "1" : "0")).join("");
    for (const finder of ["10111010000", "00001011101"]) {
      for (let at = drawn.indexOf(finder); at !== -1; at = drawn.indexOf(finder, at + 1)) score += 40;
    }
  }
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const module = modules[y]![x]!;
      if (module) dark++;
      if (x + 1 < size && y + 1 < size) {
        if (module === modules[y]![x + 1] && module === modules[y + 1]![x] && module === modules[y + 1]![x + 1]) {
          score += 3;
        }
      }
    }
  }
  return score + Math.floor(Math.abs((dark * 100) / (size * size) - 50) / 5) * 10;
}

/** The QR code of a text as rows of modules, true for dark; null when the text is too long to encode. */
export function qrCode(text: string): boolean[][] | null {
  const encoded = codewords(text);
  if (!encoded) return null;
  const { version, bytes } = encoded;
  const size = version * 4 + 17;
  const modules = Array.from({ length: size }, () => Array<boolean>(size).fill(false));
  const fixed = Array.from({ length: size }, () => Array<boolean>(size).fill(false));
  const set = (x: number, y: number, dark: boolean) => {
    if (x < 0 || y < 0 || x >= size || y >= size) return;
    modules[y]![x] = dark;
    fixed[y]![x] = true;
  };

  for (let at = 0; at < size; at++) {
    set(6, at, at % 2 === 0);
    set(at, 6, at % 2 === 0);
  }
  for (const [centerX, centerY] of [
    [3, 3],
    [size - 4, 3],
    [3, size - 4],
  ] as const) {
    for (let dy = -4; dy <= 4; dy++) {
      for (let dx = -4; dx <= 4; dx++) {
        const ring = Math.max(Math.abs(dx), Math.abs(dy));
        set(centerX + dx, centerY + dy, ring !== 2 && ring !== 4);
      }
    }
  }
  const centers = alignmentCenters(version, size);
  const last = centers.length - 1;
  centers.forEach((centerY, row) => {
    centers.forEach((centerX, column) => {
      if ((row === 0 && column === 0) || (row === 0 && column === last) || (row === last && column === 0)) return;
      for (let dy = -2; dy <= 2; dy++) {
        for (let dx = -2; dx <= 2; dx++) set(centerX + dx, centerY + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1);
      }
    });
  });
  const format = (mask: number) => {
    let rest = mask;
    for (let round = 0; round < 10; round++) rest = (rest << 1) ^ ((rest >>> 9) * 0x537);
    const bits = ((mask << 10) | rest) ^ 0x5412;
    const bit = (at: number) => ((bits >>> at) & 1) === 1;
    for (let at = 0; at <= 5; at++) set(8, at, bit(at));
    set(8, 7, bit(6));
    set(8, 8, bit(7));
    set(7, 8, bit(8));
    for (let at = 9; at < 15; at++) set(14 - at, 8, bit(at));
    for (let at = 0; at < 8; at++) set(size - 1 - at, 8, bit(at));
    for (let at = 8; at < 15; at++) set(8, size - 15 + at, bit(at));
    set(8, size - 8, true);
  };
  format(0);
  if (version >= 7) {
    let rest = version;
    for (let round = 0; round < 12; round++) rest = (rest << 1) ^ ((rest >>> 11) * 0x1f25);
    const bits = (version << 12) | rest;
    for (let at = 0; at < 18; at++) {
      const dark = ((bits >>> at) & 1) === 1;
      set(size - 11 + (at % 3), Math.floor(at / 3), dark);
      set(Math.floor(at / 3), size - 11 + (at % 3), dark);
    }
  }

  let placed = 0;
  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5;
    for (let step = 0; step < size; step++) {
      for (let side = 0; side < 2; side++) {
        const x = right - side;
        const y = ((right + 1) & 2) === 0 ? size - 1 - step : step;
        if (fixed[y]![x] || placed >= bytes.length * 8) continue;
        modules[y]![x] = ((bytes[placed >>> 3]! >>> (7 - (placed & 7))) & 1) === 1;
        placed++;
      }
    }
  }

  const flip = (mask: number) => {
    for (let y = 0; y < size; y++) {
      for (let x = 0; x < size; x++) {
        if (!fixed[y]![x] && masks[mask]!(x, y)) modules[y]![x] = !modules[y]![x];
      }
    }
  };
  let best = 0;
  let lowest = Infinity;
  for (let mask = 0; mask < masks.length; mask++) {
    flip(mask);
    format(mask);
    const score = penalty(modules);
    if (score < lowest) [best, lowest] = [mask, score];
    flip(mask);
  }
  flip(best);
  format(best);
  return modules;
}
