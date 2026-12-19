import { expect, test } from "vitest";
import { EventActorKind, EventOutcome, EventSource, EventType } from "~/gen/emailauthn/v1/event_pb";
import {
  ACTOR_KINDS,
  advancedCount,
  eventFilter,
  filterErrors,
  isFiltered,
  OUTCOMES,
  SOURCES,
} from "./filter";

const USER = "01a26c0d-bdbf-7375-8ea1-c9d1dd947b7e";
const NOW = Date.UTC(2026, 11, 12, 12, 0, 30);

function params(values: Record<string, string>) {
  return (key: string) => values[key] ?? "";
}

test("an empty query filters nothing", () => {
  const get = params({});
  expect(isFiltered(get)).toBe(false);
  expect(eventFilter(get, "projects/p", NOW)).toEqual({
    types: [],
    outcome: EventOutcome.UNSPECIFIED,
    actorKind: EventActorKind.UNSPECIFIED,
    actorId: "",
    endUser: "",
    email: "",
    ipAddress: "",
    requestId: "",
    startTime: undefined,
    endTime: undefined,
    sources: [],
  });
});

test("every parameter narrows the filter", () => {
  const get = params({
    types: "sign_in.failed,oidc_client.secret_created,no.such_event",
    outcome: "failure",
    actor: "api_key",
    actor_id: USER.toUpperCase(),
    user: USER,
    email: " ada@example.com ",
    ip: "203.0.113.7",
    request: "req-1",
    sources: "mcp,dashboard",
    range: "1h",
  });
  const filter = eventFilter(get, "projects/p", NOW);
  expect(filter.types).toEqual([EventType.SIGN_IN_FAILED, EventType.OIDC_CLIENT_SECRET_CREATED]);
  expect(filter.outcome).toBe(EventOutcome.FAILURE);
  expect(filter.actorKind).toBe(EventActorKind.API_KEY);
  expect(filter.actorId).toBe(USER);
  expect(filter.endUser).toBe(`projects/p/users/${USER}`);
  expect(filter.email).toBe("ada@example.com");
  expect(filter.ipAddress).toBe("203.0.113.7");
  expect(filter.requestId).toBe("req-1");
  expect(filter.sources).toEqual([EventSource.DASHBOARD, EventSource.MCP]);
  expect(Number(filter.startTime?.seconds)).toBe(Date.UTC(2026, 11, 12, 11, 0, 0) / 1000);
  expect(filter.endTime).toBeUndefined();
  expect(isFiltered(get)).toBe(true);
  expect(advancedCount(get)).toBe(6);
});

test("a custom range sends both ends, in local time", () => {
  const get = params({ range: "custom", from: "2026-12-01T09:00", to: "2026-12-02T09:00" });
  const filter = eventFilter(get, undefined, NOW);
  expect(Number(filter.startTime?.seconds)).toBe(new Date("2026-12-01T09:00").getTime() / 1000);
  expect(Number(filter.endTime?.seconds)).toBe(new Date("2026-12-02T09:00").getTime() / 1000);
});

test("a value the server would refuse is kept out of the filter and named", () => {
  const cases: Record<
    string,
    { values: Record<string, string>; error: "actorId" | "user" | "to" }
  > = {
    "an actor ID that is not a UUID": {
      values: { actor_id: "owner@example.com" },
      error: "actorId",
    },
    "a user ID that is not a UUID": { values: { user: "ada" }, error: "user" },
    "an end before the start": {
      values: { range: "custom", from: "2026-12-02T09:00", to: "2026-12-01T09:00" },
      error: "to",
    },
  };
  for (const [name, { values, error }] of Object.entries(cases)) {
    const get = params(values);
    expect(filterErrors(get)[error], name).toBeDefined();
    const filter = eventFilter(get, "projects/p", NOW);
    expect([filter.actorId, filter.endUser, filter.endTime], name).toEqual(["", "", undefined]);
  }
});

test("a user filter needs a project to name the user in", () => {
  expect(eventFilter(params({ user: USER }), undefined, NOW).endUser).toBe("");
});

test("the URL names an outcome, an actor kind, and a source by its lowercased enum name", () => {
  expect(OUTCOMES.map((option) => option.param)).toEqual(["success", "failure"]);
  expect(ACTOR_KINDS.map((option) => option.param)).toEqual([
    "user",
    "account",
    "api_key",
    "personal_token",
    "bootstrap_token",
    "system",
    "anonymous",
  ]);
  expect(SOURCES.map((option) => option.param)).toEqual([
    "api",
    "hosted",
    "dashboard",
    "admin_api",
    "mcp",
    "oidc",
    "system",
  ]);
});
