import { describe, expect, test } from "vitest";
import { parseSessionName, parseUserName, sessionName, userName } from "../src/index.js";
import vectors from "./vectors.json" with { type: "json" };

const { project, user, session } = vectors.names;

describe("names", () => {
  test("builds a user name and a session name", () => {
    expect(userName(project, user)).toBe(vectors.names.userName);
    expect(sessionName(project, user, session)).toBe(vectors.names.sessionName);
  });

  test("parses them back", () => {
    expect(parseUserName(vectors.names.userName)).toEqual({ project, user });
    expect(parseSessionName(vectors.names.sessionName)).toEqual({ project, user, session });
  });

  test.each(vectors.names.invalidUserNames)("refuses the user name %j", (name) => {
    expect(() => parseUserName(name)).toThrow(TypeError);
  });

  test.each(vectors.names.invalidSessionNames)("refuses the session name %j", (name) => {
    expect(() => parseSessionName(name)).toThrow(TypeError);
  });
});
