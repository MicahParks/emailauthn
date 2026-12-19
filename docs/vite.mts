import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

import type { createProcessor } from "@mdx-js/mdx";
import type mdx from "@mdx-js/rollup";
import type remarkGfm from "remark-gfm";
import type { BundledLanguage, createCssVariablesTheme, createHighlighter } from "shiki";

import { remarkScreenshots } from "./screenshots.mts";
import { codeTitle, remarkSnippets } from "./snippets.mts";
import type { DocsGroup, Heading, Section } from "./ui/types.ts";

export const DOCS_DIR = path.dirname(fileURLToPath(import.meta.url));
const PAGES_FILE = path.join(DOCS_DIR, "pages.json");
const PAGES_MODULE = "virtual:docs/pages";
const SEARCH_MODULE = "virtual:docs/search";

const SHARED = [
  "react",
  "react-dom",
  "react-router",
  "minisearch",
  "@awesome.me/webawesome-pro",
  "@fortawesome/fontawesome-svg-core",
  "@fortawesome/react-fontawesome",
  "@fortawesome/sharp-regular-svg-icons",
];

const LANGUAGES = [
  "bash",
  "csharp",
  "css",
  "dart",
  "docker",
  "dotenv",
  "go",
  "hcl",
  "html",
  "http",
  "ini",
  "java",
  "json",
  "kotlin",
  "nginx",
  "python",
  "rust",
  "swift",
  "toml",
  "tsx",
  "typescript",
  "xml",
  "yaml",
];

type MdNode = {
  type: string;
  depth?: number;
  value?: string;
  children?: MdNode[];
  data?: { hProperties?: Record<string, unknown> };
};

type HastNode = {
  type: string;
  tagName?: string;
  value?: string;
  properties?: Record<string, unknown>;
  data?: { meta?: string };
  children?: HastNode[];
};

export function pageFile(slug: string) {
  return `${slug || "index"}.mdx`;
}

export function pagePath(slug: string) {
  return slug ? `/docs/${slug}` : "/docs";
}

export function readPages(): DocsGroup[] {
  return JSON.parse(readFileSync(PAGES_FILE, "utf8")) as DocsGroup[];
}

export function pageSources(groups = readPages()) {
  return groups.flatMap((group) =>
    group.pages.map((page) => ({
      ...page,
      group: group.group,
      file: path.join(DOCS_DIR, pageFile(page.slug)),
    })),
  );
}

function text(node: MdNode): string {
  if (node.value !== undefined && node.type !== "mdxjsEsm") return node.value;
  return (node.children ?? []).map(text).join(node.type === "list" ? " " : "");
}

export function slugify(value: string) {
  return value
    .replace(/([A-Z]{2,})(\d+)/g, "$1 $2")
    .replace(/([a-z\d]+)([A-Z]{2,})/g, "$1 $2")
    .replace(/([a-z\d])([A-Z])/g, "$1 $2")
    .replace(/([A-Z]+)([A-Z][a-rt-z\d]+)/g, "$1 $2")
    .toLowerCase()
    .replace(/&/g, " and ")
    .replace(/['’]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
}

export function outline(tree: MdNode) {
  const headings: Heading[] = [];
  const bodies: string[][] = [[]];
  const taken = new Map<string, number>();
  for (const node of tree.children ?? []) {
    if (node.type === "heading" && (node.depth === 2 || node.depth === 3)) {
      const title = text(node);
      const base = slugify(title) || "section";
      const count = (taken.get(base) ?? 0) + 1;
      taken.set(base, count);
      const id = count === 1 ? base : `${base}-${count}`;
      node.data = {
        ...node.data,
        hProperties: { ...node.data?.hProperties, id },
      };
      headings.push({ depth: node.depth, id, text: title });
      bodies.push([]);
    } else {
      bodies.at(-1)!.push(text(node));
    }
  }
  return {
    headings,
    bodies: bodies.map((parts) => parts.join(" ").replace(/\s+/g, " ").trim()),
  };
}

function remarkOutline() {
  return (tree: MdNode) => {
    outline(tree);
  };
}

function escapeHtml(value: string) {
  return value.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
}

type Highlighter = Awaited<ReturnType<typeof createHighlighter>>;

function rehypeCode(load: () => Promise<Highlighter>) {
  return async (tree: HastNode) => {
    const highlighter = await load();
    const loaded = highlighter.getLoadedLanguages();
    const walk = (node: HastNode) => {
      for (const child of node.children ?? []) {
        const code = child.children?.[0];
        if (child.tagName !== "pre" || code?.tagName !== "code") {
          walk(child);
          continue;
        }
        const className = code.properties?.className;
        const language = Array.isArray(className)
          ? String(className[0]).replace(/^language-/, "")
          : "text";
        if (language !== "text" && !loaded.includes(language)) {
          throw new Error(
            `code block language "${language}" is not loaded; add it to LANGUAGES in docs/vite.mts`,
          );
        }
        const value =
          code.children
            ?.map((t) => t.value ?? "")
            .join("")
            .replace(/\n$/, "") ?? "";
        const { tokens } = highlighter.codeToTokens(value, {
          lang: language as BundledLanguage,
          theme: "css-variables",
        });
        const html = tokens
          .map(
            (line) =>
              `<span>${line.map((token) => `<span style="color:${token.color}">${escapeHtml(token.content)}</span>`).join("")}</span>`,
          )
          .join("\n");
        const title = codeTitle(code.data?.meta);
        child.properties = {
          language,
          code: value,
          html,
          ...(title ? { title } : {}),
        };
        child.children = [];
      }
    };
    walk(tree);
  };
}

/** Tools are the packages the frontend passes in; its config casts the plugins this returns to its own Vite types. */
type Tools = {
  mdx: typeof mdx;
  createProcessor: typeof createProcessor;
  remarkGfm: typeof remarkGfm;
  createHighlighter: typeof createHighlighter;
  createCssVariablesTheme: typeof createCssVariablesTheme;
};

type DevServer = {
  watcher: {
    add(path: string): void;
    on(event: "add", listener: (file: string) => void): void;
  };
  moduleGraph: {
    getModulesByFile(file: string): Set<object> | undefined;
    invalidateModule(module: object): void;
  };
};

export function docs({
  mdx,
  createProcessor,
  remarkGfm,
  createHighlighter,
  createCssVariablesTheme,
}: Tools): unknown[] {
  let highlighter: Promise<Highlighter> | undefined;
  const load = () =>
    (highlighter ??= createHighlighter({
      themes: [
        createCssVariablesTheme({
          name: "css-variables",
          variablePrefix: "--shiki-",
        }),
      ],
      langs: LANGUAGES,
    }));
  let strict = true;
  const readOutline = (file: string) =>
    outline(
      createProcessor({ remarkPlugins: [remarkGfm] }).parse(readFileSync(file, "utf8")) as MdNode,
    );
  return [
    {
      enforce: "pre",
      ...mdx({
        remarkPlugins: [
          remarkGfm,
          remarkSnippets,
          [remarkScreenshots, { strict: () => strict }],
          remarkOutline,
        ],
        rehypePlugins: [() => rehypeCode(load)],
        providerImportSource: path.join(DOCS_DIR, "ui/components.tsx"),
      }),
    },
    {
      name: "docs",
      config(config: { root?: string }, env: { command: string }) {
        strict = env.command === "build";
        return {
          resolve: { dedupe: SHARED },
          server: { fs: { allow: [config.root ?? process.cwd(), DOCS_DIR] } },
        };
      },
      configureServer(server: DevServer) {
        server.watcher.add(DOCS_DIR);
        server.watcher.on("add", (file) => {
          if (!file.startsWith(DOCS_DIR) || !file.endsWith(".light.webp")) return;
          const page = `${path.dirname(file)}.mdx`;
          for (const module of server.moduleGraph.getModulesByFile(page) ?? []) {
            server.moduleGraph.invalidateModule(module);
          }
        });
      },
      async buildEnd() {
        const closing = highlighter;
        highlighter = undefined;
        (await closing)?.dispose();
      },
      resolveId(id: string) {
        if (id === PAGES_MODULE || id === SEARCH_MODULE) return "\0" + id;
      },
      load(this: { addWatchFile: (file: string) => void }, id: string) {
        if (id !== "\0" + PAGES_MODULE && id !== "\0" + SEARCH_MODULE) return;
        this.addWatchFile(PAGES_FILE);
        const groups = readPages();
        const pages = pageSources(groups);
        for (const page of pages) this.addWatchFile(page.file);
        const outlines = new Map(pages.map((page) => [page.slug, readOutline(page.file)]));
        if (id === "\0" + PAGES_MODULE) {
          const withHeadings = groups.map((group) => ({
            ...group,
            pages: group.pages.map((page) => ({
              ...page,
              headings: outlines.get(page.slug)!.headings,
            })),
          }));
          return `export const groups = ${JSON.stringify(withHeadings)};`;
        }
        const sections: Section[] = pages.flatMap((page) => {
          const { headings, bodies } = outlines.get(page.slug)!;
          return bodies.map((body, i) => {
            const heading = i === 0 ? undefined : headings[i - 1];
            return {
              id: heading ? `${page.slug}#${heading.id}` : page.slug,
              slug: page.slug,
              page: page.title,
              heading: heading?.text ?? "",
              anchor: heading?.id ?? "",
              text: body,
            };
          });
        });
        return `export const sections = ${JSON.stringify(sections)};`;
      },
    },
  ];
}
