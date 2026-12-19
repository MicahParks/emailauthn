import { EVENT_GROUPS, wireName, type Tone } from "~/data/event-groups";
import {
  EventActorKind,
  EventOutcome,
  EventSource,
  EventType,
  type Event,
} from "~/gen/emailauthn/v1/event_pb";

const kinds = new Map<EventType, { label: string; tone: Tone }>(
  EVENT_GROUPS.flatMap((group) => group.kinds.map((kind) => [EventType[kind.name], kind])),
);

export function eventKind(type: EventType): { label: string; tone: Tone } {
  return kinds.get(type) ?? { label: "Other event", tone: "neutral" };
}

export function eventTypeName(type: EventType): string {
  return wireName(EventType[type] ?? "");
}

export const OUTCOME_LABELS: [EventOutcome, string][] = [
  [EventOutcome.SUCCESS, "Succeeded"],
  [EventOutcome.FAILURE, "Failed"],
];

export const SOURCE_LABELS: [EventSource, string][] = [
  [EventSource.API, "API"],
  [EventSource.HOSTED, "Hosted page"],
  [EventSource.DASHBOARD, "Dashboard"],
  [EventSource.ADMIN_API, "Management API"],
  [EventSource.MCP, "MCP server"],
  [EventSource.OIDC, "OpenID Connect"],
  [EventSource.SYSTEM, "System"],
];

export const ACTOR_KIND_LABELS: [EventActorKind, string][] = [
  [EventActorKind.USER, "User"],
  [EventActorKind.ACCOUNT, "Account"],
  [EventActorKind.API_KEY, "API key"],
  [EventActorKind.PERSONAL_TOKEN, "Access token"],
  [EventActorKind.BOOTSTRAP_TOKEN, "Bootstrap token"],
  [EventActorKind.SYSTEM, "System"],
  [EventActorKind.ANONYMOUS, "Anonymous"],
];

const outcomes = new Map(OUTCOME_LABELS);
const sources = new Map(SOURCE_LABELS);
const actorKinds = new Map(ACTOR_KIND_LABELS);

export function outcomeLabel(outcome: EventOutcome): string {
  return outcomes.get(outcome) ?? "";
}

export function sourceLabel(source: EventSource): string {
  return sources.get(source) ?? "";
}

export function actorKindLabel(kind: EventActorKind): string {
  return actorKinds.get(kind) ?? "";
}

export function actorText(event: Event): string {
  const actor = event.actor;
  if (!actor) return "";
  return actor.label || actorKindLabel(actor.kind);
}

export function reasonText(reason: string): string {
  const words = reason.trim().replaceAll("_", " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

export function eventSubject(event: Event): string {
  return event.target?.label || event.email;
}

export function targetTypeText(type: string): string {
  return type.replaceAll("_", " ");
}
