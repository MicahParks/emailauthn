import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { faFilterSlash } from "@fortawesome/sharp-regular-svg-icons/faFilterSlash";
import { faMagnifyingGlass } from "@fortawesome/sharp-regular-svg-icons/faMagnifyingGlass";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { FieldHint } from "./FieldHint";
import { inputValue } from "./form";
import { EmptyState } from "./Page";

export function FilterBar({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap items-end gap-x-3 gap-y-3 px-5 py-4">{children}</div>;
}

export function FilterSearch({
  label,
  placeholder,
  value,
  code = false,
  error,
  onChange,
}: {
  label: string;
  placeholder: string;
  value: string;
  code?: boolean;
  error?: string;
  onChange: (value: string) => void;
}) {
  const [draft, setDraft] = useState(value);
  const commit = useRef(onChange);
  useEffect(() => {
    commit.current = onChange;
  });
  const committed = useRef(value);
  useEffect(() => {
    if (value === committed.current) return;
    committed.current = value;
    setDraft(value);
  }, [value]);
  useEffect(() => {
    if (draft === committed.current) return;
    const timer = setTimeout(() => {
      committed.current = draft;
      commit.current(draft);
    }, 300);
    return () => clearTimeout(timer);
  }, [draft]);
  return (
    <wa-input
      className="min-w-0 flex-1 basis-56"
      type={code ? "text" : "search"}
      size="s"
      label={label}
      placeholder={placeholder}
      autocomplete="off"
      spellcheck={false}
      with-clear
      value={draft}
      onInput={(event) => setDraft(inputValue(event))}
    >
      {!code && <FontAwesomeIcon slot="start" icon={faMagnifyingGlass} />}
      {error && <FieldHint error={error} />}
    </wa-input>
  );
}

export function ClearFilters({
  label = "Clear filters",
  onClear,
}: {
  label?: string;
  onClear: () => void;
}) {
  return (
    <wa-button size="s" appearance="outlined" onClick={onClear}>
      {label}
    </wa-button>
  );
}

export function NoMatch({
  title,
  clearLabel,
  onClear,
  children,
}: {
  title: string;
  clearLabel?: string;
  onClear: () => void;
  children: ReactNode;
}) {
  return (
    <EmptyState
      icon={faFilterSlash}
      title={title}
      action={<ClearFilters label={clearLabel} onClear={onClear} />}
    >
      {children}
    </EmptyState>
  );
}
