import type { Locator, Page } from "@playwright/test";

import type { Clip } from "./capture";

const PATTERNS = [
  "[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}",
  "\\bea_[a-z]{2,4}_[A-Za-z0-9_-]{4,}",
  "…[A-Za-z0-9_-]{4}\\b",
];

const LITERALS: [string, string][] = [
  ["http://localhost:5176", "http://localhost:8080"],
  ["localhost:5176", "localhost:8080"],
  ["owner@example.com", "admin@example.com"],
];

const HEX = "0123456789abcdef";
const DIGITS = "0123456789";
const ALPHANUMERIC = `abcdefghijklmnopqrstuvwxyz${"abcdefghijklmnopqrstuvwxyz".toUpperCase()}${DIGITS}`;

const KEY_LENGTH = 32;

type Rules = {
  literals: [string, string][];
  patterns: string[];
  tokens: Record<string, string>;
};

export type ScrubOptions = {
  replace?: [string, string][];
  patterns?: string[];
};

export function xorshift(seed: number): () => number {
  let state = seed;
  return () => {
    state ^= state << 13;
    state ^= state >>> 17;
    state ^= state << 5;
    return state >>> 0;
  };
}

function prng(seed: string): () => number {
  let h = 2166136261;
  for (const c of seed) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
  const next = xorshift(h);
  return () => next() / 4294967296;
}

function fake(real: string, seed: string): string {
  const next = prng(seed);
  const pick = (set: string) => set[Math.floor(next() * set.length)];
  if (/^[0-9a-f]{8}-/.test(real)) {
    return real.replace(/[0-9a-f]/g, (c, i: number) =>
      i === 14 ? c : i === 19 ? pick("89ab") : pick(HEX),
    );
  }
  const prefix = real.match(/^(?:ea_[a-z]+_|…)/)?.[0] ?? "";
  const rest = real.slice(prefix.length);
  const set = /^\d+$/.test(rest) ? DIGITS : ALPHANUMERIC;
  const length = prefix.startsWith("ea_") ? Math.min(rest.length, KEY_LENGTH) : rest.length;
  return prefix + Array.from({ length }, () => pick(set)).join("");
}

function scan(roots: Element[], { rules, clip }: { rules: Rules; clip: Clip | null }): string[] {
  const unknown: string[] = [];
  const patterns = rules.patterns.map((source) => new RegExp(source, "g"));
  const shows = (node: Node) => {
    if (!clip) return true;
    let box: DOMRect;
    if (node.nodeType === Node.TEXT_NODE) {
      const range = document.createRange();
      range.selectNodeContents(node);
      box = range.getBoundingClientRect();
    } else {
      box = (node as Element).getBoundingClientRect();
    }
    if (box.width === 0 && box.height === 0) return false;
    return (
      box.right > clip.x &&
      box.left < clip.x + clip.width &&
      box.bottom > clip.y &&
      box.top < clip.y + clip.height
    );
  };
  const rewrite = (text: string, node: Node) => {
    let out = text;
    for (const [from, to] of rules.literals) out = out.split(from).join(to);
    for (const pattern of patterns) {
      out = out.replace(pattern, (match) => {
        const known = rules.tokens[match];
        if (known !== undefined) return known;
        if (!unknown.includes(match) && shows(node)) unknown.push(match);
        return match;
      });
    }
    return out;
  };
  const skipped = /^(STYLE|SCRIPT|NOSCRIPT|TEMPLATE)$/;
  const visit = (node: Node) => {
    if (node.nodeType === Node.TEXT_NODE) {
      const text = node.nodeValue ?? "";
      const next = rewrite(text, node);
      if (next !== text) node.nodeValue = next;
      return;
    }
    const element = node as HTMLElement & { value?: unknown };
    if (node.nodeType === Node.ELEMENT_NODE) {
      if (skipped.test(element.tagName)) return;
      if (/^(INPUT|TEXTAREA|WA-INPUT|WA-TEXTAREA)$/.test(element.tagName)) {
        if (typeof element.value === "string") {
          const next = rewrite(element.value, element);
          if (next !== element.value) element.value = next;
        }
      }
      if (element.tagName === "WA-QR-CODE") {
        const value = element.getAttribute("value") ?? "";
        const next = rewrite(value, element);
        if (next !== value) element.setAttribute("value", next);
      }
      if (element.shadowRoot) visit(element.shadowRoot);
      if (element instanceof HTMLSlotElement) {
        for (const assigned of element.assignedNodes({ flatten: true })) visit(assigned);
      }
    }
    for (const child of node.childNodes) visit(child);
  };
  for (const root of roots) visit(root);
  return unknown;
}

function overlaps(box: Clip, clip: Clip): boolean {
  return (
    box.x + box.width > clip.x &&
    box.x < clip.x + clip.width &&
    box.y + box.height > clip.y &&
    box.y < clip.y + clip.height
  );
}

export async function scrub(
  page: Page,
  clip: Clip,
  name: string,
  tokens: Map<string, string>,
  options: ScrubOptions,
): Promise<void> {
  const rules = (): Rules => ({
    literals: [...LITERALS, ...(options.replace ?? [])],
    patterns: [...PATTERNS, ...(options.patterns ?? [])],
    tokens: Object.fromEntries(tokens),
  });
  const roots: [Locator, Clip | null][] = [[page.locator(":root"), clip]];
  for (const frame of page.frames().slice(1)) {
    const box = await frame
      .frameElement()
      .then((element) => element.boundingBox())
      .catch(() => null);
    if (box && overlaps(box, clip)) roots.push([frame.locator(":root"), null]);
  }
  for (const [root, within] of roots) {
    const unknown = await root.evaluateAll(scan, { rules: rules(), clip: within });
    for (const real of unknown) {
      const stand = fake(real, `${name}:${tokens.size}`);
      tokens.set(real, stand);
      tokens.set(stand, stand);
    }
    if (unknown.length > 0) await root.evaluateAll(scan, { rules: rules(), clip: within });
  }
}
