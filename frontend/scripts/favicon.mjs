import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const path = (relative) => fileURLToPath(new URL(relative, import.meta.url));
const logo = JSON.parse(readFileSync(path("../app/ui/logo.json"), "utf8"));
const palette = readFileSync(
  path("../node_modules/@awesome.me/webawesome-pro/dist/styles/color/palettes/rudimentary.css"),
  "utf8",
);

function tint(name) {
  const match = new RegExp(`--wa-color-${name}:\\s*(#[0-9a-f]{6})`).exec(palette);
  if (!match) throw new Error(`the palette has no ${name}`);
  return match[1];
}

const cut = logo.favicon;
const width = 47;
const height = (width * logo.height) / logo.width;
const x = (64 - width) / 2;
// The envelope outweighs the key above it, so the mark looks low when its box is centered.
const lift = 3;
const y = (64 - ((logo.height + cut.top) * width) / logo.width) / 2 - lift;
const mark =
  `<svg x="${x.toFixed(2)}" y="${y.toFixed(2)}" width="${width}" height="${height.toFixed(2)}" viewBox="0 0 ${logo.width} ${logo.height}" overflow="visible" fill="none" stroke-width="${cut.stroke}">` +
  `<path stroke="#fff" d="${cut.envelope}"/><path stroke="#fff" d="${cut.key}"/></svg>`;
writeFileSync(
  path("../public/favicon.svg"),
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="${tint("indigo-50")}"/>${mark}</svg>\n`,
);
