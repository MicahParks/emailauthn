import { locales } from "@micahparks/emailauthn-web/core";
import { describe, expect, it } from "vitest";
import { browserLocale, hostedText, pageStrings, sentences } from "./strings";

const marks = (text: string) => [...text.matchAll(/\{\w+\}/g)].map(([mark]) => mark).sort();

describe("pageStrings", () => {
  const english = pageStrings.en!;

  it("has a table for every locale the sign-in element speaks", () => {
    expect(Object.keys(pageStrings).sort()).toEqual(Object.keys(locales).sort());
  });

  it.each(Object.entries(pageStrings))("%s fills what English fills", (_, table) => {
    expect(Object.keys(table).sort()).toEqual(Object.keys(english).sort());
    for (const [key, text] of Object.entries(table)) {
      expect(text.trim(), key).not.toBe("");
      expect(text.toLowerCase(), key).not.toContain("emailauthn");
      expect(marks(text), key).toEqual(marks(english[key as keyof typeof english]));
    }
  });

  it("shadows none of the sign-in element's strings", () => {
    expect(Object.keys(english).filter((key) => key in locales.en!)).toEqual([]);
  });
});

describe("hostedText", () => {
  const cases: Record<string, { tag: string; locale: string; title: string; closeTab: string }> = {
    "a supported locale": {
      tag: "de",
      locale: "de",
      title: "Anmelden",
      closeTab: "Sie können diesen Tab schließen.",
    },
    "a region of a supported language": {
      tag: "pt-PT",
      locale: "pt-BR",
      title: "Entrar",
      closeTab: "Você pode fechar esta aba.",
    },
    "an unsupported locale": {
      tag: "xx",
      locale: "en",
      title: "Sign in",
      closeTab: "You can close this tab.",
    },
  };
  it.each(Object.entries(cases))("%s", (_, { tag, locale, title, closeTab }) => {
    const text = hostedText(tag);
    expect(text.locale).toBe(locale);
    expect(text.strings.title).toBe(title);
    expect(text.strings.closeTab).toBe(closeTab);
  });
});

describe("sentences", () => {
  const cases: Record<string, { locale: string; want: string }> = {
    "a space between sentences": { locale: "en", want: "One. Two. Three." },
    "none in Japanese": { locale: "ja", want: "One.Two.Three." },
  };
  it.each(Object.entries(cases))("%s", (_, { locale, want }) => {
    expect(sentences(hostedText(locale).strings, "One.", "Two.", "Three.")).toBe(want);
  });
});

describe("browserLocale", () => {
  const cases: Record<string, { languages: string[]; want: string }> = {
    "the first supported language": { languages: ["xx", "nl-BE", "fr"], want: "nl" },
    "English when it comes first": { languages: ["en-GB", "de"], want: "en" },
    "an underscore tag": { languages: ["pt_BR"], want: "pt-BR" },
    "English when nothing is supported": { languages: ["xx", "yy"], want: "en" },
    "English with no languages": { languages: [], want: "en" },
  };
  it.each(Object.entries(cases))("%s", (_, { languages, want }) => {
    expect(browserLocale(languages)).toBe(want);
  });
});
