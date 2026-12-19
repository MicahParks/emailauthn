import { expect, test } from "vitest";
import { groupFiles } from "./files";

test("files that share a description show as one directory", () => {
  const chart = "The chart at this version.";
  const groups = groupFiles([
    { path: "variables.env", description: "The variables." },
    { path: "helm/values.yaml", description: "Your values." },
    { path: "helm/emailauthn/Chart.yaml", description: chart },
    { path: "helm/emailauthn/templates/deployment.yaml", description: chart },
    { path: "README.md", description: "This list." },
  ]);
  expect(groups.map((group) => [group.path, group.files.length])).toEqual([
    ["variables.env", 1],
    ["helm/values.yaml", 1],
    ["helm/emailauthn/", 2],
    ["README.md", 1],
  ]);
});
