import jsqr from "jsqr";
import { describe, expect, test } from "vitest";
import { qrCode } from "../src/core/qr.js";

// jsqr is CommonJS typed as an ES module: its function is its own `default`, which both module systems agree on.
const jsQR = jsqr.default;
const quietZone = 4;
const pixelsPerModule = 4;

/** Level M's byte capacity of each version, from the standard's table. */
const capacities = [
  14, 26, 42, 62, 84, 106, 122, 152, 180, 213, 251, 287, 331, 362, 412, 450, 504, 560, 624, 666,
] as const;

/** Draws a symbol as a scanner sees it: black modules on white, inside a quiet zone. */
function render(modules: readonly (readonly boolean[])[]): { pixels: Uint8ClampedArray; width: number } {
  const width = (modules.length + quietZone * 2) * pixelsPerModule;
  const pixels = new Uint8ClampedArray(width * width * 4).fill(255);
  modules.forEach((row, y) => {
    row.forEach((dark, x) => {
      if (!dark) return;
      for (let dy = 0; dy < pixelsPerModule; dy++) {
        for (let dx = 0; dx < pixelsPerModule; dx++) {
          const at = (((y + quietZone) * pixelsPerModule + dy) * width + (x + quietZone) * pixelsPerModule + dx) * 4;
          pixels.fill(0, at, at + 3);
        }
      }
    });
  });
  return { pixels, width };
}

function scan(modules: readonly (readonly boolean[])[]) {
  const { pixels, width } = render(modules);
  return jsQR(pixels, width, width, { inversionAttempts: "dontInvert" });
}

function encoded(text: string): boolean[][] {
  const modules = qrCode(text);
  if (!modules) throw new Error(`${JSON.stringify(text)} did not encode`);
  return modules;
}

const otpauth =
  "otpauth://totp/Acme%20Corp:ada.lovelace%40example.com?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=Acme%20Corp&digits=6";

describe("qrCode", () => {
  const payloads: Record<string, string> = {
    "a short ASCII string": "Hello, world",
    "an authenticator app's otpauth URI": otpauth,
    "the largest payload the encoder takes, 666 bytes": "0123456789abcdef".repeat(41) + "0123456789",
    "text outside ASCII, as UTF-8": "Grüße, Ada ✓ — 日本語のテキスト 🔐",
  };
  for (const [name, text] of Object.entries(payloads)) {
    test(`${name} reads back exactly`, () => {
      const read = scan(encoded(text));
      expect(read?.data).toBe(text);
      expect(read?.binaryData).toEqual([...new TextEncoder().encode(text)]);
    });
  }

  test("the otpauth URI is about the length an enrollment carries", () => {
    expect(otpauth.length).toBeGreaterThan(110);
    expect(otpauth.length).toBeLessThan(130);
  });

  test("each version holds exactly its capacity, and the matrix is square at 4 × version + 17", () => {
    capacities.forEach((capacity, index) => {
      const version = index + 1;
      const full = encoded("x".repeat(capacity));
      expect(full).toHaveLength(version * 4 + 17);
      for (const row of full) expect(row).toHaveLength(version * 4 + 17);
      expect(scan(full)?.version).toBe(version);
      if (version < capacities.length) expect(encoded("x".repeat(capacity + 1))).toHaveLength(version * 4 + 21);
    });
  });

  test("every version reads back, version information included", () => {
    capacities.forEach((capacity, index) => {
      const text = Array.from({ length: capacity }, (_, at) => String.fromCharCode(33 + ((at * 7) % 94))).join("");
      const read = scan(encoded(text));
      expect(read?.version).toBe(index + 1);
      expect(read?.data).toBe(text);
    });
  });

  test("UTF-8 counts bytes, not characters, against the capacity", () => {
    expect(encoded("é".repeat(333))).toHaveLength(97);
    expect(qrCode("é".repeat(334))).toBeNull();
  });

  test("a payload past the largest version is refused", () => {
    expect(qrCode("x".repeat(667))).toBeNull();
    expect(qrCode("x".repeat(10_000))).toBeNull();
  });

  test("the empty string is the smallest symbol", () => {
    expect(encoded("")).toHaveLength(21);
  });

  test("a damaged symbol still reads, so its error correction codewords are right", () => {
    const modules = encoded("Hello, world");
    const size = modules.length;
    for (let y = size - 4; y < size; y++) {
      for (let x = size - 4; x < size; x++) modules[y]![x] = !modules[y]![x];
    }
    expect(scan(modules)?.data).toBe("Hello, world");
  });
});
