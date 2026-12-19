import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/dropdown/dropdown.js";
import "@awesome.me/webawesome-pro/dist/components/dropdown-item/dropdown-item.js";
import { callUnaryMethod, useTransport } from "@connectrpc/connect-query";
import { faDownload } from "@fortawesome/sharp-regular-svg-icons/faDownload";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { SecurityEventService } from "~/gen/emailauthn/admin/v1/security_event_service_pb";
import { ExportFormat } from "~/gen/emailauthn/admin/v1/user_pb";
import { usePagedExport } from "~/ui/Download";
import { dropdownValue } from "~/ui/dropdown";
import { exportName, type EventFilter } from "./filter";

const FORMATS = {
  csv: { format: ExportFormat.CSV, type: "text/csv", label: "CSV" },
  jsonl: { format: ExportFormat.JSONL, type: "application/x-ndjson", label: "JSON lines" },
};

export function ExportMenu({
  parent,
  filter,
  scope,
}: {
  parent: string;
  filter: EventFilter;
  scope: string;
}) {
  const transport = useTransport();
  const pages = usePagedExport();
  const run = (key: keyof typeof FORMATS) => {
    const { format, type, label } = FORMATS[key];
    return pages.run(
      {
        name: exportName(scope, key),
        type,
        done: `Events exported as ${label}. The export is itself logged.`,
      },
      (pageToken) =>
        callUnaryMethod(transport, SecurityEventService.method.exportSecurityEvents, {
          parent,
          filter,
          format,
          pageToken,
        }),
    );
  };
  return (
    <wa-dropdown
      placement="bottom-end"
      onwa-select={(event: Event) => {
        const value = dropdownValue(event);
        if (value === "csv" || value === "jsonl") void run(value);
      }}
    >
      <wa-button slot="trigger" appearance="outlined" with-caret loading={pages.pending}>
        <FontAwesomeIcon slot="start" icon={faDownload} />
        Export
      </wa-button>
      <wa-dropdown-item value="csv">
        CSV
        <span slot="details">for a spreadsheet</span>
      </wa-dropdown-item>
      <wa-dropdown-item value="jsonl">
        JSON lines
        <span slot="details">one event per line</span>
      </wa-dropdown-item>
    </wa-dropdown>
  );
}
