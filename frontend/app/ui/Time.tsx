import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { formatDateTime, formatRelative, toDate } from "~/api/time";

export function Time({
  value,
  fallback = "—",
}: {
  value: Timestamp | undefined;
  fallback?: string;
}) {
  const date = toDate(value);
  if (!date) return <span className="text-quiet">{fallback}</span>;
  return (
    <time dateTime={date.toISOString()} title={formatDateTime(value)} className="whitespace-nowrap">
      {formatRelative(value)}
    </time>
  );
}

export function Moment({
  value,
  fallback = "—",
}: {
  value: Timestamp | undefined;
  fallback?: string;
}) {
  if (!value) return <span className="text-quiet">{fallback}</span>;
  return (
    <>
      {formatDateTime(value)} <span className="text-quiet">({formatRelative(value)})</span>
    </>
  );
}
