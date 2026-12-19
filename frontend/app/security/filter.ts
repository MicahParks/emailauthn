import { timestampFromDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import { EVENT_GROUPS, wireName } from "~/data/event-groups";
import { ACTOR_KIND_LABELS, OUTCOME_LABELS, SOURCE_LABELS } from "~/data/events";
import { listParam } from "~/data/params";
import { rangeStart } from "~/data/range";
import { EventActorKind, EventOutcome, EventSource, EventType } from "~/gen/emailauthn/v1/event_pb";

export const CUSTOM_RANGE = "custom";

export const OUTCOMES = OUTCOME_LABELS.map(([outcome, label]) => ({
  param: EventOutcome[outcome].toLowerCase(),
  outcome,
  label,
}));

export const ACTOR_KINDS = ACTOR_KIND_LABELS.map(([kind, label]) => ({
  param: EventActorKind[kind].toLowerCase(),
  kind,
  label,
}));

export const SOURCES = SOURCE_LABELS.map(([source, label]) => ({
  param: EventSource[source].toLowerCase(),
  source,
  label,
}));

const ADVANCED_KEYS = ["actor", "actor_id", "user", "ip", "request", "sources"] as const;
export const FILTER_KEYS = [
  "types",
  "outcome",
  "range",
  "from",
  "to",
  "email",
  ...ADVANCED_KEYS,
] as const;

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const kinds = EVENT_GROUPS.flatMap((group) => group.kinds);

type Read = (key: string) => string;

function isUuid(text: string): boolean {
  return UUID.test(text.trim());
}

function localTime(text: string): Timestamp | undefined {
  if (text === "") return undefined;
  const date = new Date(text);
  return Number.isNaN(date.getTime()) ? undefined : timestampFromDate(date);
}

export function filterErrors(get: Read) {
  const from = localTime(get("from"));
  const to = localTime(get("to"));
  return {
    actorId:
      get("actor_id") !== "" && !isUuid(get("actor_id"))
        ? "An actor ID is a UUID, such as 01a26c0d-bdbf-7375-8ea1-c9d1dd947b7e."
        : undefined,
    user:
      get("user") !== "" && !isUuid(get("user"))
        ? "A user ID is a UUID. Copy it from the user's page."
        : undefined,
    to:
      get("range") === CUSTOM_RANGE && from && to && to.seconds <= from.seconds
        ? "The end must be after the start."
        : undefined,
  };
}

export function eventFilter(get: Read, project: string | undefined, now = Date.now()) {
  const errors = filterErrors(get);
  const typeNames = listParam(get("types"));
  const sourceNames = listParam(get("sources"));
  const custom = get("range") === CUSTOM_RANGE;
  const user = get("user").trim();
  return {
    types: kinds
      .filter((kind) => typeNames.includes(wireName(kind.name)))
      .map((kind) => EventType[kind.name]),
    outcome:
      OUTCOMES.find((option) => option.param === get("outcome"))?.outcome ??
      EventOutcome.UNSPECIFIED,
    actorKind:
      ACTOR_KINDS.find((option) => option.param === get("actor"))?.kind ??
      EventActorKind.UNSPECIFIED,
    actorId: errors.actorId ? "" : get("actor_id").trim().toLowerCase(),
    endUser: project && user !== "" && !errors.user ? `${project}/users/${user.toLowerCase()}` : "",
    email: get("email").trim(),
    ipAddress: get("ip").trim(),
    requestId: get("request").trim(),
    startTime: custom ? localTime(get("from")) : rangeStart(get("range"), now),
    endTime: custom && !errors.to ? localTime(get("to")) : undefined,
    sources: SOURCES.filter((option) => sourceNames.includes(option.param)).map(
      (option) => option.source,
    ),
  };
}

export type EventFilter = ReturnType<typeof eventFilter>;

export function isFiltered(get: Read): boolean {
  return FILTER_KEYS.some((key) => get(key) !== "");
}

export function advancedCount(get: Read): number {
  return ADVANCED_KEYS.filter((key) => get(key) !== "").length;
}

export function clearedFilters(): Record<string, string> {
  return Object.fromEntries(FILTER_KEYS.map((key) => [key, ""]));
}

export function exportName(scope: string, extension: string, now = new Date()): string {
  return `security-events-${scope}-${now.toISOString().slice(0, 10)}.${extension}`;
}
