import { getComments } from "@bufbuild/protoplugin";

export function comment(desc) {
  return (getComments(desc).leading ?? "")
    .split("\n")
    .map((line) => line.trim())
    .join(" ")
    .trim();
}

export function takeSentence(text, sentence) {
  const pattern = new RegExp(`(^|\\s)${sentence}\\.(\\s|$)`);
  if (!pattern.test(text)) {
    return [text, false];
  }
  return [text.replace(pattern, " ").trim(), true];
}

export function fieldBehavior(field) {
  const [rest, required] = takeSentence(comment(field), "Required");
  const [description, outputOnly] = takeSentence(rest, "Output only");
  return { description, required, outputOnly };
}

export function aipLinks(text) {
  return text.replace(/AIP-(\d+)/g, "[AIP-$1](https://google.aip.dev/$1)");
}
