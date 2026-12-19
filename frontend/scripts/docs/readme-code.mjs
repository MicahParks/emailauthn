import * as fs from "node:fs";
import * as path from "node:path";

const languages = {
  python: {
    header: /^(import |from )/,
    file: "tests/readme/access_token.py",
    snippet: "python.py",
  },
  kotlin: {
    header: /^(package |import )/,
    file: "src/test/kotlin/com/emailauthn/readme/AccessTokenVerifier.kt",
    snippet: "kotlin.kt",
  },
  swift: {
    header: /^\s*(import |#if |#endif)/,
    file: "ReadmeChecks/Sources/ReadmeChecks/AccessTokenVerifier.swift",
    snippet: "swift.swift",
  },
  dart: {
    header: /^import /,
    file: "test/readme/access_token_verifier.dart",
    snippet: "dart.dart",
  },
  rust: {
    header: /^use /,
    file: "tests/readme/token_verifier.rs",
    snippet: "rust.rs",
  },
};

export function readmeCodeProblems(repo) {
  const problems = [];
  for (const [language, { header, file, snippet }] of Object.entries(languages)) {
    const tested = path.join("clients", language, file);
    const lines = fs.readFileSync(path.join(repo, tested), "utf8").split("\n");
    const start = lines.findIndex((line) => line.trim() !== "" && !header.test(line));
    const imports = lines
      .slice(0, start)
      .map((line) => line.trim())
      .filter((line) => line !== "" && !line.startsWith("package "));
    const code = lines.slice(start).join("\n").trim();
    for (const label of [
      path.join("clients", language, "README.md"),
      path.join("docs/snippets/verify-access-token", snippet),
    ]) {
      const text = fs.readFileSync(path.join(repo, label), "utf8");
      if (!text.includes(code)) {
        problems.push(`${label} does not show the code ${tested} tests`);
      }
      for (const line of imports) {
        if (!text.includes(line)) {
          problems.push(`${label} lacks \`${line}\`, which ${tested} needs`);
        }
      }
    }
  }
  return problems;
}
