import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/dialog/dialog.js";
import type WaInput from "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faMagnifyingGlass } from "@fortawesome/sharp-regular-svg-icons/faMagnifyingGlass";
import type MiniSearch from "minisearch";
import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router";

import type { Section } from "./types";

type Result = Pick<Section, "id" | "slug" | "page" | "heading" | "anchor"> & { snippet: string };

let index: Promise<{ search: MiniSearch<Section>; text: Map<string, string> }> | undefined;

function loadIndex() {
  index ??= Promise.all([import("minisearch"), import("virtual:docs/search")]).then(
    ([{ default: MiniSearch }, { sections }]) => {
      const search = new MiniSearch<Section>({
        fields: ["page", "heading", "text"],
        storeFields: ["slug", "page", "heading", "anchor"],
        searchOptions: { boost: { page: 3, heading: 2 }, prefix: true, fuzzy: 0.2 },
      });
      search.addAll(sections);
      return { search, text: new Map(sections.map((section) => [section.id, section.text])) };
    },
  );
  index.catch(() => {
    index = undefined;
  });
  return index;
}

function preload() {
  loadIndex().catch(() => {});
}

function snippetOf(text: string, terms: string[]) {
  const lower = text.toLowerCase();
  const at = Math.min(
    ...terms.map((term) => lower.indexOf(term)).filter((i) => i >= 0),
    text.length,
  );
  const start = Math.max(0, at - 40);
  return (
    (start > 0 ? "…" : "") + text.slice(start, start + 160) + (start + 160 < text.length ? "…" : "")
  );
}

export function sectionHref(result: Pick<Section, "slug" | "anchor">) {
  return (
    (result.slug ? `/docs/${result.slug}` : "/docs") + (result.anchor ? `#${result.anchor}` : "")
  );
}

export function SearchButton({ onOpen }: { onOpen: () => void }) {
  return (
    <wa-button
      appearance="outlined"
      size="s"
      className="docs-search-button"
      onClick={() => {
        preload();
        onOpen();
      }}
    >
      <FontAwesomeIcon icon={faMagnifyingGlass} slot="start" />
      Search docs
      <kbd slot="end" className="hidden font-mono text-xs text-quiet sm:inline">
        Ctrl K
      </kbd>
    </wa-button>
  );
}

export function SearchDialog({
  open,
  onOpen,
  onClose,
}: {
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
}) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<Result[]>();
  const [selected, setSelected] = useState(0);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const field = useRef<WaInput>(null);
  const navigate = useNavigate();

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        onOpen();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onOpen]);

  useEffect(() => {
    if (!query.trim()) {
      setResults(undefined);
      setFailed(false);
      return;
    }
    let current = true;
    const show = ({ search, text }: Awaited<ReturnType<typeof loadIndex>>) => {
      if (!current) return;
      setFailed(false);
      const found = search.search(query).slice(0, 12);
      setResults(
        found.map((hit) => ({
          id: hit.id as string,
          slug: hit.slug as string,
          page: hit.page as string,
          heading: hit.heading as string,
          anchor: hit.anchor as string,
          snippet: snippetOf(text.get(hit.id as string) ?? "", hit.terms),
        })),
      );
      setSelected(0);
    };
    loadIndex().then(show, () => {
      if (current) setFailed(true);
    });
    return () => {
      current = false;
    };
  }, [query, attempt]);

  const go = (result: Result | undefined) => {
    if (!result) return;
    onClose();
    void navigate(sectionHref(result));
  };

  return (
    <wa-dialog
      label="Search the docs"
      open={open}
      light-dismiss
      data-wide
      onwa-show={preload}
      onwa-hide={(event: Event) => {
        if (event.target !== event.currentTarget) return;
        onClose();
        setQuery("");
      }}
    >
      <wa-input
        ref={(element: WaInput | null) => {
          field.current = element;
        }}
        autofocus
        type="search"
        label="Search"
        data-label-hidden
        placeholder="Search the docs"
        value={query}
        onInput={(event) => setQuery((event.target as HTMLInputElement).value)}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown") {
            event.preventDefault();
            setSelected((i) => Math.min(i + 1, (results?.length ?? 1) - 1));
          } else if (event.key === "ArrowUp") {
            event.preventDefault();
            setSelected((i) => Math.max(i - 1, 0));
          } else if (event.key === "Enter") {
            go(results?.[selected]);
          }
        }}
      >
        <FontAwesomeIcon icon={faMagnifyingGlass} slot="start" />
      </wa-input>
      {failed && (
        <div role="alert" className="mt-4 flex flex-wrap items-center gap-x-3 gap-y-2 px-3 text-sm">
          <span>Search could not load.</span>
          <wa-button
            appearance="outlined"
            size="s"
            onClick={() => {
              setAttempt((count) => count + 1);
              field.current?.focus();
            }}
          >
            Try again
          </wa-button>
        </div>
      )}
      {query.trim() && results && !failed && (
        <ul className="mt-4 flex flex-col gap-1" aria-label="Results">
          {results.length === 0 && (
            <li className="px-3 py-2 text-sm text-quiet">Nothing matches.</li>
          )}
          {results.map((result, i) => (
            <li key={result.id}>
              <a
                href={sectionHref(result)}
                className={`block px-3 py-2 ${i === selected ? "bg-brand-quiet" : "hover:bg-lowered"}`}
                onClick={(event) => {
                  event.preventDefault();
                  go(result);
                }}
                onMouseEnter={() => setSelected(i)}
              >
                <span className="block text-sm font-semibold">
                  {result.page}
                  {result.heading && <span className="text-quiet"> › {result.heading}</span>}
                </span>
                <span className="mt-0.5 block text-xs text-quiet">{result.snippet}</span>
              </a>
            </li>
          ))}
        </ul>
      )}
    </wa-dialog>
  );
}
