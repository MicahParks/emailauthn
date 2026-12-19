import { describe, expect, test } from "vitest";
import { type StringKey, format, locales, parts, resolveLocale, stringsFor } from "../src/core/i18n/index.js";

const placeholders = (text: string) =>
  parts(text)
    .filter((_, index) => index % 2 === 1)
    .sort();

describe("the strings tables", () => {
  test("cover the locales the instance writes emails in", () => {
    expect(Object.keys(locales).sort()).toEqual(["de", "en", "es", "fr", "it", "ja", "nl", "pt-BR"]);
  });

  for (const [locale, table] of Object.entries(locales)) {
    test(`${locale} fills every string with the values English fills`, () => {
      for (const key of Object.keys(locales.en!) as StringKey[]) {
        expect(table[key], key).not.toBe("");
        expect(placeholders(table[key]), key).toEqual(placeholders(locales.en![key]));
      }
    });

    test(`${locale} never names the product behind the sign-in`, () => {
      for (const [key, text] of Object.entries(table)) expect(text.toLowerCase(), key).not.toContain("emailauthn");
    });
  }
});

describe("resolveLocale", () => {
  const cases: Record<string, string> = {
    de: "de",
    "de-AT": "de",
    DE_ch: "de",
    "pt-BR": "pt-BR",
    "pt-br": "pt-BR",
    pt: "pt-BR",
    "pt-PT": "pt-BR",
    "en-US": "en",
    "ja-JP-u-ca-japanese": "ja",
    zh: "en",
    "": "en",
    "  fr-CA ": "fr",
  };
  for (const [tag, want] of Object.entries(cases)) {
    test(`${JSON.stringify(tag)} is ${want}`, () => {
      expect(resolveLocale(tag)).toBe(want);
    });
  }
});

describe("format", () => {
  test("fills named values and drops unknown ones", () => {
    expect(format("Sign in to {product}", { product: "Acme" })).toBe("Sign in to Acme");
    expect(format("{a} and {b}", { a: "one" })).toBe("one and ");
  });

  test("stringsFor lays overrides over the locale's table", () => {
    const strings = stringsFor("nl-BE", { title: "Welkom" });
    expect(strings.title).toBe("Welkom");
    expect(strings.signOut).toBe("Uitloggen");
  });
});
