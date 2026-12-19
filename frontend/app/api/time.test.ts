import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { expect, test } from "vitest";
import { formatRelative } from "./time";

test("formatRelative picks the largest fitting unit", () => {
  const now = Date.UTC(2026, 10, 8, 12, 0, 0);
  const at = (offsetSeconds: number) => timestampFromDate(new Date(now + offsetSeconds * 1000));
  expect(formatRelative(at(-20), now)).toBe("just now");
  expect(formatRelative(at(-120), now)).toBe("2 minutes ago");
  expect(formatRelative(at(-3 * 3600), now)).toBe("3 hours ago");
  expect(formatRelative(at(-86_400), now)).toBe("yesterday");
  expect(formatRelative(at(5 * 86_400), now)).toBe("in 5 days");
  expect(formatRelative(undefined, now)).toBe("");
});

test("formatRelative names a time under a minute ahead", () => {
  const now = Date.UTC(2026, 10, 8, 12, 0, 0);
  const at = (offsetSeconds: number) => timestampFromDate(new Date(now + offsetSeconds * 1000));
  expect(formatRelative(at(20), now)).toBe("within a minute");
  expect(formatRelative(at(300), now)).toBe("in 5 minutes");
});
