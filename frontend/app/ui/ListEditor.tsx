import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import type WaInput from "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { faXmark } from "@fortawesome/sharp-regular-svg-icons/faXmark";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useEffect, useImperativeHandle, useRef, useState, type FormEvent, type Ref } from "react";
import { inputValue } from "./form";

export type ListDraft = { clear: () => void; refuseTyped: (why: string) => boolean };

export function ListEditor({
  label,
  placeholder,
  values,
  disabled = false,
  pending = false,
  emptyText,
  firstIsDefault = false,
  ref,
  onChange,
}: {
  label: string;
  placeholder: string;
  values: string[];
  disabled?: boolean;
  pending?: boolean;
  emptyText: string;
  firstIsDefault?: boolean;
  ref?: Ref<ListDraft>;
  onChange: (values: string[], added?: () => void) => void;
}) {
  const [draft, setDraft] = useState("");
  const [refusal, setRefusal] = useState({ why: "" });
  const input = useRef<WaInput>(null);
  const said = useRef<HTMLParagraphElement>(null);
  const edit = (text: string) => {
    setDraft(text);
    setRefusal({ why: "" });
  };
  useImperativeHandle(ref, () => ({
    clear: () => edit(""),
    refuseTyped: (why) => {
      if (draft.trim() === "") return false;
      setRefusal({ why });
      input.current?.focus();
      return true;
    },
  }));
  useEffect(() => {
    said.current?.scrollIntoView({ block: "nearest" });
  }, [refusal]);
  const add = (event: FormEvent) => {
    event.preventDefault();
    const value = draft.trim();
    if (value === "" || pending) return;
    const added = () => setDraft((current) => (current.trim() === value ? "" : current));
    setRefusal({ why: "" });
    if (values.includes(value)) added();
    else onChange([...values, value], added);
  };
  return (
    <div className="flex flex-col gap-3">
      {values.length === 0 ? (
        <p className="text-sm text-quiet">{emptyText}</p>
      ) : (
        <ul className="divide-y divide-line line">
          {values.map((value, index) => (
            <li key={value} className="flex items-center justify-between gap-3 py-1.5 pr-1.5 pl-3">
              <code className="min-w-0 font-mono text-[0.8125rem] break-all">{value}</code>
              <span className="flex shrink-0 items-center gap-2">
                {firstIsDefault && index === 0 && values.length > 1 && (
                  <span className="text-xs text-quiet">default</span>
                )}
                {!disabled && (
                  <button
                    type="button"
                    className="p-2 text-quiet hover:bg-lowered"
                    aria-label={`Remove ${value}`}
                    disabled={pending}
                    onClick={() => onChange(values.filter((other) => other !== value))}
                  >
                    <FontAwesomeIcon icon={faXmark} className="size-3.5" />
                  </button>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
      {!disabled && (
        <form onSubmit={add} className="flex flex-wrap items-end gap-2">
          <wa-input
            ref={(element: WaInput | null) => {
              input.current = element;
            }}
            className="min-w-0 flex-1 basis-64"
            label={label}
            placeholder={placeholder}
            value={draft}
            onInput={(event) => edit(inputValue(event))}
          />
          <wa-button
            type="submit"
            appearance="outlined"
            loading={pending}
            disabled={draft.trim() === ""}
          >
            <FontAwesomeIcon slot="start" icon={faPlus} />
            Add
          </wa-button>
          {refusal.why && (
            <p ref={said} role="alert" className="basis-full scroll-mb-3 text-sm text-danger-text">
              {refusal.why}
            </p>
          )}
        </form>
      )}
    </div>
  );
}
