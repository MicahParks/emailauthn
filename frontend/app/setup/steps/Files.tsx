import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/details/details.js";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faDownload } from "@fortawesome/sharp-regular-svg-icons/faDownload";
import { useState } from "react";
import type { File } from "~/gen/emailauthn/setup/v1/setup_pb";
import { CodeBlock } from "~/ui/CodeBlock";
import { download } from "~/ui/Download";
import { Panel, SecretValue } from "../fields";
import { groupFiles } from "../files";
import { useSetup } from "../session";
import { StepForm } from "../Shell";

function baseOf(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1);
}

function Contents({ file }: { file: File }) {
  const [shown, setShown] = useState(!file.secret);
  return (
    <div className="flex flex-col gap-3">
      {shown ? (
        <CodeBlock code={file.content} label={file.path} />
      ) : (
        <p className="text-sm text-pretty text-quiet">
          This file holds secrets, so its contents are hidden.
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {file.secret && (
          <wa-button size="s" appearance="outlined" onClick={() => setShown(!shown)}>
            {shown ? "Hide the contents" : "Show the contents"}
            <span className="sr-only"> of {file.path}</span>
          </wa-button>
        )}
        <wa-button
          size="s"
          appearance="outlined"
          onClick={() => download(baseOf(file.path), file.content, "text/plain")}
        >
          Download this file<span className="sr-only">, {file.path}</span>
        </wa-button>
      </div>
    </div>
  );
}

function Summary({
  path,
  description,
  secret,
  count,
}: {
  path: string;
  description: string;
  secret: boolean;
  count: number;
}) {
  return (
    <span slot="summary" className="flex min-w-0 flex-col gap-0.5">
      <span className="flex flex-wrap items-center gap-2">
        <code className="font-mono text-sm font-medium wrap-anywhere">{path}</code>
        {count > 1 && <span className="text-sm text-quiet">{count} files</span>}
        {secret && (
          <wa-badge variant="warning" appearance="filled-outlined">
            Secret
          </wa-badge>
        )}
      </span>
      <span className="text-sm text-pretty text-quiet">{description}</span>
    </span>
  );
}

function FileList({ files }: { files: File[] }) {
  return (
    <div className="flex flex-col gap-2">
      {groupFiles(files).map((group) => (
        <wa-details key={group.path} name="setup-files">
          <Summary
            path={group.path}
            description={group.description}
            secret={group.files.some((file) => file.secret)}
            count={group.files.length}
          />
          {group.files.length === 1 ? (
            <Contents file={group.files[0]} />
          ) : (
            <div className="flex flex-col gap-2">
              {group.files.map((file) => (
                <wa-details key={file.path} appearance="plain">
                  <code slot="summary" className="font-mono text-sm wrap-anywhere">
                    {file.path}
                  </code>
                  <Contents file={file} />
                </wa-details>
              ))}
            </div>
          )}
        </wa-details>
      ))}
    </div>
  );
}

export function FilesStep() {
  const { built, saved, downloaded, markDownloaded } = useSetup();
  const files = built?.files;
  if (!files) return null;
  const save = () => {
    download(files.archiveName, new Uint8Array(files.archive), "application/zip");
    markDownloaded();
  };
  return (
    <StepForm
      title="Your files"
      lede="Download them now. Setup stores nothing, so this download is the only copy of the secrets it generated."
    >
      {downloaded && !saved && (
        <wa-callout variant="warning">
          You downloaded an earlier build. This one generated other secrets: use the files of one
          download together, never a mix of the two.
        </wa-callout>
      )}
      <section className="flex flex-col gap-4 bg-raised p-5 shadow-hard-s line sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="min-w-0">
            <h2 className="font-mono text-base font-medium wrap-anywhere">{files.archiveName}</h2>
            <p className="text-sm text-quiet">
              {files.files.length} files, with README.md listing them and the next steps.
            </p>
          </div>
          <wa-button variant="brand" size="l" onClick={save}>
            <FontAwesomeIcon slot="start" icon={faDownload} />
            {saved ? "Download again" : "Download"}
          </wa-button>
        </div>
        {saved && (
          <p role="status" className="text-sm text-pretty text-success-text">
            Downloaded. Keep it somewhere safe, and close setup when you are done: nothing is left
            behind.
          </p>
        )}
      </section>

      {files.bootstrapToken !== "" && (
        <Panel title="Bootstrap token">
          <p className="text-pretty text-quiet">
            It is in terraform/provider.env, and the configuration holds only its SHA-256. It acts
            as an instance admin through the management API, so keep it like a password.
          </p>
          <SecretValue value={files.bootstrapToken} label="the bootstrap token" />
        </Panel>
      )}

      <Panel title="Next steps">
        <ol className="flex flex-col gap-6">
          {files.steps.map((step, index) => (
            <li key={step.title} className="flex gap-4">
              <span
                aria-hidden="true"
                className="flex size-7 shrink-0 items-center justify-center bg-brand-quiet text-sm font-semibold text-brand-text"
              >
                {index + 1}
              </span>
              <div className="flex min-w-0 flex-1 flex-col gap-2">
                <h3 className="font-semibold">{step.title}</h3>
                <p className="text-pretty">{step.text}</p>
                {step.commands.length > 0 && (
                  <CodeBlock
                    code={step.commands.join("\n")}
                    label={`the commands of ${step.title}`}
                  />
                )}
              </div>
            </li>
          ))}
        </ol>
      </Panel>

      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-semibold">What is in the download</h2>
        <FileList files={files.files} />
      </section>
    </StepForm>
  );
}
