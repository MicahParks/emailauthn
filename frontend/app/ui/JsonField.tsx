import "@awesome.me/webawesome-pro/dist/components/textarea/textarea.js";
import type { JsonObject } from "@bufbuild/protobuf";
import { formatCount } from "~/data/format";
import { FieldHint } from "./FieldHint";
import { inputValue } from "./form";

export function jsonText(value: JsonObject | undefined): string {
  return JSON.stringify(value ?? {}, null, 2);
}

export function parseJsonObject(
  text: string,
  limitBytes: number,
): { value: JsonObject; error?: undefined } | { value?: undefined; error: string } {
  let parsed: unknown;
  try {
    parsed = JSON.parse(text.trim() === "" ? "{}" : text);
  } catch {
    return { error: "This is not valid JSON. Check the quotes, commas, and braces." };
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    return { error: 'Use a JSON object, such as {"plan": "team"}.' };
  }
  const size = new TextEncoder().encode(JSON.stringify(parsed)).length;
  if (size > limitBytes) {
    return {
      error: `This is ${formatCount(size)} bytes as JSON. The limit is ${formatCount(limitBytes)}.`,
    };
  }
  return { value: parsed as JsonObject };
}

export function JsonField({
  label,
  hint,
  value,
  error,
  readonly = false,
  onChange,
}: {
  label: string;
  hint: string;
  value: string;
  error?: string;
  readonly?: boolean;
  onChange: (value: string) => void;
}) {
  return (
    <wa-textarea
      label={label}
      rows={5}
      resize="vertical"
      spellcheck={false}
      value={value}
      readonly={readonly}
      data-code
      onInput={(event) => onChange(inputValue(event))}
    >
      <FieldHint hint={hint} error={error} />
    </wa-textarea>
  );
}
