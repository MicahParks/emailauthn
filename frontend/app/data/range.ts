import { timestampFromMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { toDate } from "~/api/time";
import { AnalyticsInterval } from "~/gen/emailauthn/dashboard/v1/analytics_pb";

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
export const DAY = 24 * HOUR;

export type AnalyticsRange = {
  id: string;
  label: string;
  phrase: string;
  interval: AnalyticsInterval;
  step: number;
  buckets: number;
};

const WEEK: AnalyticsRange = {
  id: "7d",
  label: "7 days",
  phrase: "the last 7 days",
  interval: AnalyticsInterval.DAY,
  step: DAY,
  buckets: 7,
};

export const QUARTER: AnalyticsRange = {
  id: "90d",
  label: "90 days",
  phrase: "the last 90 days",
  interval: AnalyticsInterval.DAY,
  step: DAY,
  buckets: 90,
};

export const ANALYTICS_RANGES: AnalyticsRange[] = [
  {
    id: "24h",
    label: "24 hours",
    phrase: "the last 24 hours",
    interval: AnalyticsInterval.HOUR,
    step: HOUR,
    buckets: 24,
  },
  WEEK,
  {
    id: "30d",
    label: "30 days",
    phrase: "the last 30 days",
    interval: AnalyticsInterval.DAY,
    step: DAY,
    buckets: 30,
  },
  QUARTER,
];

export function analyticsRange(id: string): AnalyticsRange {
  return ANALYTICS_RANGES.find((range) => range.id === id) ?? WEEK;
}

export function analyticsWindow(range: AnalyticsRange, now = Date.now()) {
  const end = Math.floor(now / range.step) * range.step + range.step;
  return {
    startTime: timestampFromMs(end - range.buckets * range.step),
    endTime: timestampFromMs(end),
    interval: range.interval,
  };
}

const hourTick = new Intl.DateTimeFormat(undefined, { hour: "numeric" });
const hourFull = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
});
const dayTick = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  timeZone: "UTC",
});

export function bucketLabel(
  range: AnalyticsRange,
  time: Timestamp | undefined,
  full = false,
): string {
  const date = toDate(time);
  if (!date) return "";
  if (range.interval !== AnalyticsInterval.HOUR) return dayTick.format(date);
  return (full ? hourFull : hourTick).format(date);
}

export const EVENT_RANGES = [
  { id: "1h", label: "Last hour", span: HOUR },
  { id: "24h", label: "Last 24 hours", span: DAY },
  { id: "7d", label: "Last 7 days", span: 7 * DAY },
  { id: "30d", label: "Last 30 days", span: 30 * DAY },
];

export function rangeStart(id: string, now = Date.now()): Timestamp | undefined {
  const range = EVENT_RANGES.find((candidate) => candidate.id === id);
  if (!range) return undefined;
  return timestampFromMs(Math.floor((now - range.span) / MINUTE) * MINUTE);
}
