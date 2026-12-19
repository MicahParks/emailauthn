import { expect, test } from "vitest";
import { editsAfter } from "./draft";

test("a save settles the edits it sent and keeps the ones made since", () => {
  const sent = { name: "Acme", footer: "", secret: "s3cret" };
  const cases: Record<string, { edits: Partial<typeof sent>; want: Partial<typeof sent> }> = {
    "nothing since": { edits: { name: "Acme", secret: "s3cret" }, want: {} },
    "a sent field edited again": { edits: { name: "Acme Inc" }, want: { name: "Acme Inc" } },
    "another field edited": {
      edits: { name: "Acme", footer: "Berlin" },
      want: { footer: "Berlin" },
    },
    "a sent field cleared": { edits: { secret: "" }, want: { secret: "" } },
  };
  for (const [name, { edits, want }] of Object.entries(cases)) {
    expect(editsAfter(edits, sent), name).toEqual(want);
  }
});
