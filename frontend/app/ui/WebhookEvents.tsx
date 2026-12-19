import "@awesome.me/webawesome-pro/dist/components/divider/divider.js";
import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import { Fragment, useMemo } from "react";
import { EVENT_GROUPS, wireName } from "~/data/event-groups";
import { selectedList } from "~/data/params";
import { EventType } from "~/gen/emailauthn/v1/event_pb";

export function WebhookEventSelect({
  value,
  onChange,
}: {
  value: EventType[];
  onChange: (value: EventType[]) => void;
}) {
  const selected = useMemo(() => value.map(String), [value]);
  return (
    <wa-select
      label="Events"
      hint="Leave it empty to receive every event."
      placeholder="All events"
      multiple
      with-clear
      max-options-visible={2}
      style={{ "--tag-max-size": "18ch" }}
      value={selected}
      onChange={(event) => onChange(selectedList(event).map(Number))}
    >
      {EVENT_GROUPS.filter((group) => !group.instance).map((group, index) => (
        <Fragment key={group.heading}>
          {index > 0 && <wa-divider />}
          <small className="block px-3 py-1 font-medium tracking-wide text-quiet uppercase">
            {group.heading}
          </small>
          {group.kinds.map(({ name, label }) => (
            <wa-option key={name} value={String(EventType[name])} label={label}>
              {label}
              <code slot="end" className="font-mono text-xs">
                {wireName(name)}
              </code>
            </wa-option>
          ))}
        </Fragment>
      ))}
    </wa-select>
  );
}
