import { de } from "./de.js";
import { en } from "./en.js";
import { es } from "./es.js";
import { fr } from "./fr.js";
import { it } from "./it.js";
import { ja } from "./ja.js";
import { nl } from "./nl.js";
import { ptBR } from "./pt-BR.js";

export type StringKey = keyof typeof en;
/** Every string the elements show. `{name}` marks a value filled in when the string is shown. */
export type Strings = Record<StringKey, string>;

export const defaultLocale = "en";

/** The locales the instance writes its emails in, each with a table of its own here. */
export const locales: Readonly<Record<string, Strings>> = { de, en, es, fr, it, ja, nl, "pt-BR": ptBR };

/** The supported locale for a BCP 47 tag, by the rule the instance picks an email's language with. */
export function resolveLocale(tag: string): string {
  const known = Object.keys(locales);
  const wanted = tag.trim().replaceAll("_", "-").toLowerCase();
  for (let rest = wanted; rest !== ""; rest = rest.slice(0, Math.max(rest.lastIndexOf("-"), 0))) {
    const exact = known.find((locale) => locale.toLowerCase() === rest);
    if (exact) return exact;
  }
  const language = wanted.split("-")[0];
  return known.find((locale) => locale.toLowerCase().split("-")[0] === language) ?? defaultLocale;
}

export function stringsFor(tag: string, overrides?: Partial<Strings>): Strings {
  return { ...locales[resolveLocale(tag)]!, ...overrides };
}

/** Splits a string at its `{name}` marks: text at even indexes, names at odd ones. */
export function parts(template: string): string[] {
  return template.split(/\{(\w+)\}/);
}

/** A string with its `{name}` marks filled: by text, or by nodes, such as an address set in bold. */
export function fill<Value>(template: string, values: Record<string, Value>): (string | Value)[] {
  return parts(template).map((part, index) => (index % 2 === 1 ? (values[part] ?? "") : part));
}

export function format(template: string, values: Record<string, string>): string {
  return fill(template, values).join("");
}
