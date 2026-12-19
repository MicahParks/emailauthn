import { timestampDate, type Timestamp } from "@bufbuild/protobuf/wkt";

export function toDate(timestamp: Timestamp | undefined): Date | undefined {
  return timestamp ? timestampDate(timestamp) : undefined;
}

export function isPast(timestamp: Timestamp | undefined): boolean {
  const date = toDate(timestamp);
  return date !== undefined && date.getTime() <= Date.now();
}

function formatter(options: Intl.DateTimeFormatOptions) {
  const format = new Intl.DateTimeFormat(undefined, options);
  return (timestamp: Timestamp | undefined): string => {
    const date = toDate(timestamp);
    return date ? format.format(date) : "";
  };
}

export const formatDateTime = formatter({ dateStyle: "medium", timeStyle: "short" });
export const formatDate = formatter({ dateStyle: "medium" });
export const formatInstant = formatter({
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
  second: "2-digit",
});
export const formatClock = formatter({ hour: "numeric", minute: "2-digit", second: "2-digit" });
export const formatDay = formatter({ month: "short", day: "numeric" });

const utcDate = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });
const utcDay = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  timeZone: "UTC",
});
const relative = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });

export function formatUtcDate(date: Date | undefined): string {
  return date ? utcDate.format(date) : "";
}

export function formatUtcDay(date: Date | undefined): string {
  return date ? utcDay.format(date) : "";
}

const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ["year", 31_536_000],
  ["month", 2_592_000],
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
];

export function formatRelative(timestamp: Timestamp | undefined, now = Date.now()): string {
  const date = toDate(timestamp);
  if (!date) return "";
  const seconds = Math.round((date.getTime() - now) / 1000);
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) return relative.format(Math.round(seconds / size), unit);
  }
  return seconds > 0 ? "within a minute" : "just now";
}
