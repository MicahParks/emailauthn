import "@awesome.me/webawesome-pro/dist/components/copy-button/copy-button.js";
import "@awesome.me/webawesome-pro/dist/components/tab-group/tab-group.js";
import "@awesome.me/webawesome-pro/dist/components/tab-panel/tab-panel.js";
import "@awesome.me/webawesome-pro/dist/components/tab/tab.js";
import type { WaTabShowEvent } from "@awesome.me/webawesome-pro/dist/events/tab-show.js";
import { Children, isValidElement, useSyncExternalStore, type ReactNode } from "react";

import { BreakableWords } from "./breakable";

export type CodeProps = {
  language?: string;
  title?: string;
  code?: string;
  html?: string;
};

const LANGUAGE_KEY = "docs-language";
const listeners = new Set<() => void>();

function readLanguage() {
  try {
    return localStorage.getItem(LANGUAGE_KEY);
  } catch {
    return null;
  }
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  window.addEventListener("storage", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", listener);
  };
}

function chooseLanguage(name: string) {
  try {
    localStorage.setItem(LANGUAGE_KEY, name);
  } catch {
    // Without storage the choice lasts until the page reloads.
  }
  for (const listener of listeners) listener();
}

function followTabs(group: HTMLElement | null, shown: string) {
  if (!group) return;
  const choose = ({ detail }: WaTabShowEvent) => {
    if (detail.name !== shown) chooseLanguage(detail.name);
  };
  group.addEventListener("wa-tab-show", choose);
  return () => group.removeEventListener("wa-tab-show", choose);
}

function Pane({ code = "", html = "", label }: CodeProps & { label: string }) {
  return (
    <div className="flex min-w-0 items-start bg-lowered">
      <pre
        tabIndex={0}
        aria-label={label}
        className="docs-pre min-w-0 flex-1 overflow-x-auto p-4 font-mono text-[0.8125rem] leading-relaxed"
      >
        <code dangerouslySetInnerHTML={{ __html: html }} />
      </pre>
      <wa-copy-button className="m-1 shrink-0" value={code} copy-label={`Copy ${label}`} />
    </div>
  );
}

export function CodeGroup({
  title,
  tag,
  label,
  children,
}: {
  title?: string;
  tag?: string;
  label?: string;
  children: ReactNode;
}) {
  const preferred = useSyncExternalStore(subscribe, readLanguage, () => null);
  const tabs = Children.toArray(children).flatMap((child) =>
    isValidElement<CodeProps>(child) ? [child.props] : [],
  );
  const names = tabs.map((tab, i) => tab.title ?? tab.language ?? `Example ${i + 1}`);
  const active = preferred && names.includes(preferred) ? preferred : names[0];
  const caption = [title, tag && label ? `${tag} ${label}` : ""].filter(Boolean).join(" ");
  return (
    <figure className="docs-code not-prose my-6 min-w-0 line">
      {(title || tag) && (
        <figcaption className="flex flex-wrap items-baseline gap-x-3 gap-y-1 bg-raised px-4 py-2 line-b">
          {title && (
            <span className="font-mono text-xs font-bold tracking-wider uppercase">
              <BreakableWords text={title} />
            </span>
          )}
          {tag && label && (
            <code className="min-w-0 font-mono text-xs break-all text-quiet">
              <span className="font-bold text-brand-text">{tag}</span> {label}
            </code>
          )}
        </figcaption>
      )}
      {tabs.length === 1 ? (
        <Pane {...tabs[0]} label={caption || names[0]} />
      ) : (
        <wa-tab-group
          ref={(group) => followTabs(group, active)}
          active={active}
          className="docs-tabs"
        >
          {names.map((name) => (
            <wa-tab key={name} panel={name}>
              {name}
            </wa-tab>
          ))}
          {tabs.map((tab, i) => (
            <wa-tab-panel key={names[i]} name={names[i]} active={names[i] === active}>
              <Pane {...tab} label={`${caption || "Example"} in ${names[i]}`} />
            </wa-tab-panel>
          ))}
        </wa-tab-group>
      )}
    </figure>
  );
}

export function Pre(props: CodeProps) {
  return (
    <CodeGroup title={props.title}>
      <Pre {...props} />
    </CodeGroup>
  );
}
