import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const SNIPPETS_DIR = path.join(path.dirname(fileURLToPath(import.meta.url)), "snippets");

export type SnippetFile = {
  file: string;
  lang: string;
  title: string;
  source?: string;
  publish?: string;
};

export const SNIPPET_LANGUAGES: SnippetFile[] = [
  { file: "curl.sh", lang: "bash", title: "cURL" },
  { file: "go.go", lang: "go", title: "Go" },
  { file: "typescript.ts", lang: "typescript", title: "TypeScript" },
  { file: "python.py", lang: "python", title: "Python" },
  { file: "kotlin.kt", lang: "kotlin", title: "Kotlin" },
  { file: "swift.swift", lang: "swift", title: "Swift" },
  { file: "dart.dart", lang: "dart", title: "Dart" },
  { file: "rust.rs", lang: "rust", title: "Rust" },
];

export type SnippetMeta = {
  title?: string;
  rpc?: string;
  key?: string;
  message?: string;
  files?: SnippetFile[];
};

export type Snippet = {
  name: string;
  dir: string;
  meta: SnippetMeta;
  tabs: (SnippetFile & { code: string })[];
  response: string | null;
};

function readMeta(dir: string): SnippetMeta {
  const metaFile = path.join(dir, "meta.json");
  return (existsSync(metaFile) ? JSON.parse(readFileSync(metaFile, "utf8")) : {}) as SnippetMeta;
}

export function snippetFiles(): (SnippetFile & { path: string })[] {
  return readdirSync(SNIPPETS_DIR)
    .sort()
    .flatMap((name) => {
      const dir = path.join(SNIPPETS_DIR, name);
      return (readMeta(dir).files ?? []).map((file) => ({
        ...file,
        path: path.join(dir, file.file),
      }));
    });
}

export function readSnippet(name: string): Snippet {
  const dir = path.join(SNIPPETS_DIR, name);
  if (!existsSync(dir)) throw new Error(`<Snippet name="${name}" />: ${dir} does not exist`);
  const meta = readMeta(dir);
  const read = (file: string) => {
    const full = path.join(dir, file);
    return existsSync(full) ? readFileSync(full, "utf8").trimEnd() : null;
  };
  const tabs = (meta.files ?? SNIPPET_LANGUAGES).flatMap((language) => {
    const code = read(language.file);
    return code === null ? [] : [{ ...language, code }];
  });
  return { name, dir, meta, tabs, response: read("response.json") };
}

type MdNode = {
  type: string;
  name?: string | null;
  lang?: string;
  meta?: string;
  value?: string;
  attributes?: { type: string; name: string; value: unknown }[];
  children?: MdNode[];
};

export type SnippetOptions = { title?: string; only?: string; response?: boolean };

const attribute = (name: string, value: string) => ({ type: "mdxJsxAttribute", name, value });

const code = (lang: string, title: string, value: string): MdNode => ({
  type: "code",
  lang,
  meta: `title="${title}"`,
  value,
});

export function snippetNodes(
  name: string,
  { title, only, response = true }: SnippetOptions = {},
): MdNode[] {
  const snippet = readSnippet(name);
  let tabs = snippet.tabs;
  if (only) {
    const wanted = only.split(",").map((s) => s.trim());
    tabs = tabs.filter((tab) => wanted.includes(tab.file.split(".")[0]));
  }
  const heading = title ?? snippet.meta.title ?? "";
  const nodes: MdNode[] = [];
  if (tabs.length > 0) {
    const attributes = [attribute("title", heading)];
    if (snippet.meta.rpc) {
      const [service, method] = snippet.meta.rpc.split(".");
      attributes.push(
        attribute("tag", "POST"),
        attribute("label", `/emailauthn.v1.${service}/${method}`),
      );
    }
    nodes.push({
      type: "mdxJsxFlowElement",
      name: "CodeGroup",
      attributes,
      children: tabs.map((tab) => code(tab.lang, tab.title, tab.code)),
    });
  }
  if (response && snippet.response) {
    nodes.push({
      type: "mdxJsxFlowElement",
      name: "CodeGroup",
      attributes: [attribute("title", tabs.length > 0 ? "Response" : heading)],
      children: [code("json", "JSON", snippet.response)],
    });
  }
  if (nodes.length === 0) throw new Error(`<Snippet name="${name}" />: no code files to show`);
  return nodes;
}

export function stringAttribute(node: Pick<MdNode, "attributes">, name: string) {
  const found = node.attributes?.find((a) => a.name === name);
  return typeof found?.value === "string" ? found.value : undefined;
}

function expand(node: MdNode) {
  if (!node.children) return;
  node.children = node.children.flatMap((child) => {
    if (child.type === "mdxJsxFlowElement" && child.name === "Snippet") {
      const name = stringAttribute(child, "name");
      if (!name) throw new Error("<Snippet /> needs a name");
      return snippetNodes(name, {
        title: stringAttribute(child, "title"),
        only: stringAttribute(child, "only"),
        response: stringAttribute(child, "response") !== "false",
      });
    }
    expand(child);
    return [child];
  });
}

export function remarkSnippets() {
  return (tree: MdNode) => expand(tree);
}

export function codeTitle(meta: string | null | undefined) {
  return meta?.match(/title="([^"]*)"/)?.[1];
}
