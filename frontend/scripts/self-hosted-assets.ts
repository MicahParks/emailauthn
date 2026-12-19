import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { DOCS_DESCRIPTION, writeDocsAssets } from "./docs/assets.mjs";

export function writeSelfHostedAssets(client: string): void {
  const docs = writeDocsAssets(client);
  writeFileSync(
    join(client, "llms.txt"),
    [
      "# EmailAuthn",
      "",
      `> ${DOCS_DESCRIPTION}`,
      "",
      "This is a self-hosted EmailAuthn instance. Its docs describe the version it runs.",
      "",
      ...docs.intro,
      ...docs.index,
      "",
      "## Optional",
      "",
      ...docs.optional,
      "",
    ].join("\n"),
  );
}
