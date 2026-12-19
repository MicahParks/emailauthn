import * as fs from "node:fs";
import * as path from "node:path";
import { toString } from "mdast-util-to-string";
import { remark } from "remark";
import remarkGfm from "remark-gfm";
import remarkMdx from "remark-mdx";
import { visit } from "unist-util-visit";

import { codeTitle, remarkSnippets } from "../../../docs/snippets.mts";
import { DOCS_DIR, pagePath, pageSources } from "../../../docs/vite.mts";

export const SITE_URL = "https://emailauthn.com";
export const REPO = path.resolve(DOCS_DIR, "..");

const parser = remark().use(remarkMdx).use(remarkGfm).use(remarkSnippets);
const writer = remark().use(remarkGfm).data("settings", {
  bullet: "-",
  emphasis: "_",
  rule: "-",
  fences: true,
});

const transparent = new Set(["Row", "Col", "div", "Cards"]);

function text(value) {
  return { type: "text", value };
}

function paragraph(children) {
  return { type: "paragraph", children };
}

function attribute(node, name) {
  const found = node.attributes?.find((a) => a.name === name);
  return typeof found?.value === "string" ? found.value : undefined;
}

function prefixFirstParagraph(children, prefix) {
  const [first, ...rest] = children;
  if (first?.type === "paragraph") return [paragraph([...prefix, ...first.children]), ...rest];
  return [paragraph(prefix), ...children];
}

function flattenElement(node, context) {
  const children = () => flattenAll(node.children, context);
  switch (node.name) {
    case null:
      return children();
    case "CodeGroup": {
      const title = attribute(node, "title");
      const tag = attribute(node, "tag");
      const label = attribute(node, "label");
      const blocks = node.children.filter((child) => child.type === "code");
      const out = [];
      const heading = [];
      if (title) heading.push({ type: "strong", children: [text(title)] });
      if (tag && label) {
        heading.push(text(heading.length ? " " : ""), {
          type: "inlineCode",
          value: `${tag} ${label}`,
        });
      }
      if (heading.length) out.push(paragraph(heading));
      for (const block of blocks) {
        const tab = codeTitle(block.meta);
        if (tab && (blocks.length > 1 || !title)) out.push(paragraph([text(`${tab}:`)]));
        out.push({ type: "code", lang: block.lang, value: block.value });
      }
      return out;
    }
    case "Note":
    case "Warning":
      return [
        {
          type: "blockquote",
          children: prefixFirstParagraph(children(), [
            { type: "strong", children: [text(`${node.name}:`)] },
            text(" "),
          ]),
        },
      ];
    case "Properties":
      return [{ type: "list", ordered: false, spread: false, children: children() }];
    case "Property": {
      const type = attribute(node, "type");
      const prefix = [{ type: "inlineCode", value: attribute(node, "name") }];
      if (type) prefix.push(text(` (${type})`));
      const body = children();
      if (body.length) prefix.push(text(": "));
      return [{ type: "listItem", spread: false, children: prefixFirstParagraph(body, prefix) }];
    }
    case "Card": {
      const link = {
        type: "link",
        url: attribute(node, "href"),
        children: [text(attribute(node, "title"))],
      };
      return [
        {
          type: "list",
          ordered: false,
          spread: false,
          children: [
            {
              type: "listItem",
              spread: false,
              children: prefixFirstParagraph(children(), [link, text(": ")]),
            },
          ],
        },
      ];
    }
    case "Screenshot":
      return [];
    case "Button":
      return [
        paragraph([
          {
            type: "link",
            url: attribute(node, "href"),
            children: [text(toString({ type: "root", children: children() }))],
          },
        ]),
      ];
    default:
      if (transparent.has(node.name)) return children();
      throw new Error(
        `${context.file}: <${node.name}> has no Markdown form; add one to frontend/scripts/docs/pages.mjs`,
      );
  }
}

const phrasing = new Set(["emphasis", "strong", "link", "delete", "break", "image", "html"]);

function trimEnd(children) {
  const last = children.at(-1);
  if (last?.type === "text") {
    last.value = last.value.trimEnd();
    if (last.value === "") return children.slice(0, -1);
  }
  return children;
}

function flatten(node, context) {
  switch (node.type) {
    case "mdxjsEsm":
    case "mdxFlowExpression":
    case "mdxTextExpression":
      return [];
    case "mdxJsxFlowElement":
    case "mdxJsxTextElement":
      return flattenElement(node, context);
    case "code":
      return [{ type: "code", lang: node.lang, value: node.value }];
    case "paragraph": {
      const children = trimEnd(flattenAll(node.children, context));
      if (children.length === 0) return [];
      if (
        children.every((c) => c.type !== "text" && c.type !== "inlineCode" && !phrasing.has(c.type))
      ) {
        return children;
      }
      return [{ ...node, children }];
    }
    default:
      if (node.children) return [{ ...node, children: flattenAll(node.children, context) }];
      return [node];
  }
}

function flattenAll(nodes, context) {
  const merged = [];
  for (const node of nodes.flatMap((n) => flatten(n, context))) {
    const previous = merged.at(-1);
    if (node.type === "list" && previous?.type === "list" && !node.ordered && !previous.ordered) {
      previous.children.push(...node.children);
    } else {
      merged.push(node);
    }
  }
  return merged;
}

export function loadPages() {
  return pageSources().map((page) => {
    const file = path.relative(REPO, page.file);
    const source = fs.readFileSync(page.file, "utf8");
    const mdx = parser.runSync(parser.parse({ value: source, path: file }));
    const tree = {
      type: "root",
      children: [
        { type: "heading", depth: 1, children: [text(page.title)] },
        ...flattenAll(mdx.children, { file }),
      ],
    };
    const links = [];
    visit(tree, "link", (node) => links.push(node.url));
    return {
      ...page,
      route: pagePath(page.slug),
      file,
      source,
      tree,
      links,
      generated: source.startsWith("{/* Generated"),
    };
  });
}

export function twinPath(route) {
  return `${route}.md`;
}

function absoluteLink(url, routes, origin) {
  if (url.startsWith("#") || !url.startsWith("/")) return url;
  const [pathname, hash] = url.split("#");
  if (routes.has(pathname)) return origin + twinPath(pathname) + (hash ? `#${hash}` : "");
  return origin + url;
}

/** `origin` prefixes root-relative links; a self-hosted build passes "" since it does not know its URL. */
export function toMarkdown(tree, routes, origin = SITE_URL) {
  const copy = structuredClone(tree);
  visit(copy, "link", (node) => {
    node.url = absoluteLink(node.url, routes, origin);
  });
  return writer.stringify(copy).trim() + "\n";
}
