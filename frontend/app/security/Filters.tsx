import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/divider/divider.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import { faSliders } from "@fortawesome/sharp-regular-svg-icons/faSliders";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { Fragment } from "react";
import { EVENT_GROUPS, wireName } from "~/data/event-groups";
import { listParam, selectedValues, type useFilters } from "~/data/params";
import { EVENT_RANGES } from "~/data/range";
import { FieldHint } from "~/ui/FieldHint";
import { ClearFilters, FilterBar, FilterSearch } from "~/ui/Filter";
import { inputValue } from "~/ui/form";
import {
  ACTOR_KINDS,
  advancedCount,
  clearedFilters,
  CUSTOM_RANGE,
  filterErrors,
  isFiltered,
  OUTCOMES,
  SOURCES,
} from "./filter";

export function EventFilters({
  filters,
  project,
  more,
  onMore,
}: {
  filters: ReturnType<typeof useFilters>;
  project: string | undefined;
  more: boolean;
  onMore: (more: boolean) => void;
}) {
  const get = filters.get;
  const errors = filterErrors(get);
  const advanced = advancedCount(get);
  const custom = get("range") === CUSTOM_RANGE;
  return (
    <>
      <FilterBar>
        <wa-select
          className="min-w-0 flex-1 basis-64 [--tag-max-size:18ch]"
          size="s"
          label="Event"
          placeholder="All events"
          multiple
          with-clear
          max-options-visible={1}
          value={listParam(get("types"))}
          onChange={(event) => filters.set({ types: selectedValues(event) })}
        >
          {EVENT_GROUPS.filter((group) => !group.instance || !project).map((group, index) => (
            <Fragment key={group.heading}>
              {index > 0 && <wa-divider />}
              <small className="block px-3 py-1 text-xs font-medium tracking-wide text-quiet uppercase">
                {group.heading}
              </small>
              {group.kinds.map((kind) => (
                <wa-option key={kind.name} value={wireName(kind.name)}>
                  {kind.label}
                </wa-option>
              ))}
            </Fragment>
          ))}
        </wa-select>
        <wa-select
          className="min-w-0 flex-1 basis-36"
          size="s"
          label="Outcome"
          placeholder="Any outcome"
          with-clear
          value={get("outcome")}
          onChange={(event) => filters.set({ outcome: selectedValues(event) })}
        >
          {OUTCOMES.map((option) => (
            <wa-option key={option.param} value={option.param}>
              {option.label}
            </wa-option>
          ))}
        </wa-select>
        <FilterSearch
          label="Address"
          placeholder="Exact email address"
          value={get("email")}
          onChange={(email) => filters.set({ email })}
        />
        <wa-select
          className="min-w-0 flex-1 basis-48"
          size="s"
          label="Time"
          placeholder="Any time"
          with-clear
          value={get("range")}
          onChange={(event) => filters.set({ range: selectedValues(event), from: "", to: "" })}
        >
          {EVENT_RANGES.map((option) => (
            <wa-option key={option.id} value={option.id}>
              {option.label}
            </wa-option>
          ))}
          <wa-divider />
          <wa-option value={CUSTOM_RANGE}>Custom range</wa-option>
        </wa-select>
        <wa-button
          size="s"
          appearance="outlined"
          aria-expanded={more}
          onClick={() => onMore(!more)}
        >
          <FontAwesomeIcon slot="start" icon={faSliders} />
          More filters
          {advanced > 0 && (
            <wa-badge slot="end" variant="brand" appearance="filled" pill>
              {advanced}
            </wa-badge>
          )}
        </wa-button>
        {isFiltered(get) && <ClearFilters onClear={() => filters.set(clearedFilters())} />}
      </FilterBar>
      {custom && (
        <div className="flex flex-wrap items-start gap-3 px-5 pb-4">
          <wa-input
            className="min-w-0 flex-1 basis-56"
            type="datetime-local"
            size="s"
            label="From"
            hint="In your time zone."
            value={get("from")}
            onChange={(event) => filters.set({ from: inputValue(event) })}
          />
          <wa-input
            className="min-w-0 flex-1 basis-56"
            type="datetime-local"
            size="s"
            label="To"
            value={get("to")}
            onChange={(event) => filters.set({ to: inputValue(event) })}
          >
            <FieldHint hint="Empty means up to now." error={errors.to} />
          </wa-input>
        </div>
      )}
      {more && (
        <div className="flex flex-wrap items-start gap-3 px-5 pb-4">
          <wa-select
            className="min-w-0 flex-1 basis-52"
            size="s"
            label="Actor"
            placeholder="Anyone"
            with-clear
            value={get("actor")}
            onChange={(event) => filters.set({ actor: selectedValues(event) })}
          >
            {ACTOR_KINDS.map((option) => (
              <wa-option key={option.param} value={option.param}>
                {option.label}
              </wa-option>
            ))}
          </wa-select>
          <FilterSearch
            code
            label="Actor ID"
            placeholder="A user, account, key, or token ID"
            value={get("actor_id")}
            error={errors.actorId}
            onChange={(value) => filters.set({ actor_id: value })}
          />
          {project && (
            <FilterSearch
              code
              label="User ID"
              placeholder="The user an event concerns"
              value={get("user")}
              error={errors.user}
              onChange={(user) => filters.set({ user })}
            />
          )}
          <FilterSearch
            code
            label="IP address"
            placeholder="203.0.113.7"
            value={get("ip")}
            onChange={(ip) => filters.set({ ip })}
          />
          <FilterSearch
            code
            label="Request ID"
            placeholder="From an error or the server log"
            value={get("request")}
            onChange={(request) => filters.set({ request })}
          />
          <wa-select
            className="min-w-0 flex-1 basis-44 [--tag-max-size:14ch]"
            size="s"
            label="Source"
            placeholder="Any source"
            multiple
            with-clear
            max-options-visible={1}
            value={listParam(get("sources"))}
            onChange={(event) => filters.set({ sources: selectedValues(event) })}
          >
            {SOURCES.map((option) => (
              <wa-option key={option.param} value={option.param}>
                {option.label}
              </wa-option>
            ))}
          </wa-select>
        </div>
      )}
    </>
  );
}
