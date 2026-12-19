import { existsSync, readFileSync } from "node:fs";
import path from "node:path";

import { stringAttribute } from "./snippets.mts";

export const SCREENSHOT_SCHEMES = ["light", "dark"] as const;

type Scheme = (typeof SCREENSHOT_SCHEMES)[number];

type MdNode = {
  type: string;
  name?: string | null;
  value?: unknown;
  attributes?: { type: string; name: string; value: unknown }[];
  children?: MdNode[];
  data?: Record<string, unknown>;
};

/** screenshotFiles is a page's picture in each scheme it was taken in: `docs/<page>/<name>.<scheme>.webp`, beside `docs/<page>.mdx`. */
export function screenshotFiles(page: string, name: string): Partial<Record<Scheme, string>> {
  const base = path.join(page.replace(/\.mdx$/, ""), name);
  const files: Partial<Record<Scheme, string>> = {};
  for (const scheme of SCREENSHOT_SCHEMES) {
    const file = `${base}.${scheme}.webp`;
    if (existsSync(file)) files[scheme] = file;
  }
  return files;
}

/** webpSize reads a WebP file's width and height from its first chunk. */
export function webpSize(file: string): { width: number; height: number } {
  const data = readFileSync(file);
  if (data.toString("latin1", 0, 4) !== "RIFF" || data.toString("latin1", 8, 12) !== "WEBP") {
    throw new Error(`${file} is not a WebP image`);
  }
  switch (data.toString("latin1", 12, 16)) {
    case "VP8X":
      return {
        width: 1 + data.readUIntLE(24, 3),
        height: 1 + data.readUIntLE(27, 3),
      };
    case "VP8L": {
      const bits = data.readUInt32LE(21);
      return {
        width: (bits & 0x3fff) + 1,
        height: ((bits >>> 14) & 0x3fff) + 1,
      };
    }
    case "VP8 ":
      return {
        width: data.readUInt16LE(26) & 0x3fff,
        height: data.readUInt16LE(28) & 0x3fff,
      };
    default:
      throw new Error(`${file} has an unknown WebP chunk`);
  }
}

const program = (body: unknown[]) => ({
  type: "Program",
  sourceType: "module",
  body,
});

function importNode(id: string, source: string): MdNode {
  return {
    type: "mdxjsEsm",
    value: `import ${id} from ${JSON.stringify(source)};`,
    data: {
      estree: program([
        {
          type: "ImportDeclaration",
          specifiers: [
            {
              type: "ImportDefaultSpecifier",
              local: { type: "Identifier", name: id },
            },
          ],
          source: {
            type: "Literal",
            value: source,
            raw: JSON.stringify(source),
          },
          attributes: [],
        },
      ]),
    },
  };
}

function expressionAttribute(name: string, id: string) {
  return {
    type: "mdxJsxAttribute",
    name,
    value: {
      type: "mdxJsxAttributeValueExpression",
      value: id,
      data: {
        estree: program([
          {
            type: "ExpressionStatement",
            expression: { type: "Identifier", name: id },
          },
        ]),
      },
    },
  };
}

/** remarkScreenshots turns `<Screenshot name alt />` into the component with each scheme's picture imported, so Vite fingerprints it, and its size. A screenshot it cannot place fails a build; in dev, while `strict()` is false, it is left out with a warning, so a page waiting for its picture does not take the dev server down. */
export function remarkScreenshots({ strict }: { strict: () => boolean }) {
  return (tree: MdNode, file: { path: string }) => {
    const imports: MdNode[] = [];
    const problem = (message: string) => {
      if (strict()) throw new Error(`${file.path}: ${message}`);
      console.warn(`docs: ${path.relative(process.cwd(), file.path)}: ${message}; left out`);
    };
    const walk = (node: MdNode) => {
      for (const child of [...(node.children ?? [])]) {
        if (child.name !== "Screenshot" || !child.type.startsWith("mdxJsx")) {
          walk(child);
          continue;
        }
        const name = stringAttribute(child, "name");
        const alt = stringAttribute(child, "alt");
        const files = name ? screenshotFiles(file.path, name) : {};
        if (child.type === "mdxJsxTextElement") {
          problem("put <Screenshot /> on a line of its own, between paragraphs");
        } else if (!name || !alt) {
          problem("<Screenshot /> needs a name and an alt");
        } else if (!files.light) {
          problem(`<Screenshot name="${name}" /> has no ${name}.light.webp; run just docs-shots`);
        }
        if (child.type === "mdxJsxTextElement" || !name || !alt || !files.light) {
          node.children = node.children!.filter((sibling) => sibling !== child);
          continue;
        }
        const { width, height } = webpSize(files.light);
        const attributes: NonNullable<MdNode["attributes"]> = [
          { type: "mdxJsxAttribute", name: "alt", value: alt },
          { type: "mdxJsxAttribute", name: "width", value: String(width) },
          { type: "mdxJsxAttribute", name: "height", value: String(height) },
        ];
        for (const scheme of SCREENSHOT_SCHEMES) {
          const image = files[scheme];
          if (!image) continue;
          const id = `_screenshot${imports.length}`;
          imports.push(importNode(id, `./${path.relative(path.dirname(file.path), image)}`));
          attributes.push(expressionAttribute(scheme, id));
        }
        child.attributes = attributes;
      }
    };
    walk(tree);
    tree.children = [...imports, ...(tree.children ?? [])];
  };
}
