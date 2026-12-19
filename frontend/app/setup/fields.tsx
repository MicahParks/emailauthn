import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/copy-button/copy-button.js";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faEye } from "@fortawesome/sharp-regular-svg-icons/faEye";
import { faEyeSlash } from "@fortawesome/sharp-regular-svg-icons/faEyeSlash";
import { useState, type HTMLAttributes, type ReactNode } from "react";
import type { Setting } from "~/gen/emailauthn/setup/v1/setup_pb";
import { ChoiceCards, type Choice } from "~/settings/ChoiceCards";
import { Code } from "~/ui/Code";
import { FieldHint } from "~/ui/FieldHint";
import { inputChecked, inputValue } from "~/ui/form";
import { Breakable } from "../../../docs/ui/breakable";
import { leftToSecretsManager, requiredNames, settingOf, twin, valueOf } from "./model";
import { useIssue, useSetup } from "./session";

const NUMERIC = /_(DAYS|PORT|CONNS)$/;
const MASK = "••••••••••••";

function isSwitch(setting: Setting): boolean {
  return (
    setting.options.length === 2 && setting.options.every((option) => /^(true|false)$/.test(option))
  );
}

function switchHint(meaning: string): string {
  const said = meaning.replace(/^true /, "");
  return said.charAt(0).toUpperCase() + said.slice(1);
}

export function Variable({ name }: { name: string }) {
  return (
    <code className="block font-mono text-xs wrap-anywhere text-quiet">
      <Breakable text={name} />
    </code>
  );
}

export function Panel({ title, children }: { title?: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-5 bg-raised p-5 line sm:p-6">
      {title && <h2 className="text-lg font-semibold">{title}</h2>}
      {children}
    </section>
  );
}

export function SecretValue({ value, label }: { value: string; label: string }) {
  const [shown, setShown] = useState(false);
  return (
    <span className="inline-flex max-w-full items-center gap-1">
      <Code wrap="anywhere" className="min-w-0">
        {shown ? value : MASK}
      </Code>
      <wa-button
        size="s"
        appearance="plain"
        className="shrink-0"
        aria-pressed={shown}
        onClick={() => setShown(!shown)}
      >
        <FontAwesomeIcon icon={shown ? faEyeSlash : faEye} />
        <span className="sr-only">
          {shown ? "Hide" : "Show"} {label}
        </span>
      </wa-button>
      <wa-copy-button className="shrink-0" value={value} copy-label={`Copy ${label}`} />
    </span>
  );
}

export function IssueGroup({
  error,
  as: Group = "div",
  className = "flex flex-col gap-2",
  children,
  ...rest
}: {
  error: string | undefined;
  as?: "div" | "section";
  className?: string;
  children: ReactNode;
} & Omit<HTMLAttributes<HTMLElement>, "className" | "children">) {
  return (
    <Group
      {...rest}
      className={`${className} outline-none!`}
      data-invalid={error ? "" : undefined}
      tabIndex={error ? -1 : undefined}
    >
      {children}
      {error && (
        <p role="alert" className="text-sm text-danger-text">
          {error}
        </p>
      )}
    </Group>
  );
}

export function Choices<T extends string | number>({
  field,
  label,
  value,
  choices,
  columns,
  onChange,
}: {
  field: string;
  label: string;
  value: T | undefined;
  choices: Choice<T>[];
  columns: string;
  onChange: (value: T) => void;
}) {
  return (
    <IssueGroup error={useIssue(field)}>
      <ChoiceCards
        label={label}
        value={value}
        choices={choices}
        columns={columns}
        onChange={onChange}
      />
    </IssueGroup>
  );
}

export function SettingField({ name, hint, note }: { name: string; hint?: string; note?: string }) {
  const { setup, answers, setVariable } = useSetup();
  const error = useIssue(name);
  const setting = settingOf(setup.settings, name);
  if (!setting) return null;
  const value = valueOf(answers, name);
  const file = valueOf(answers, twin(name));
  const notes = [
    hint ?? (isSwitch(setting) ? switchHint(setting.meaning) : setting.meaning),
    note,
    leftToSecretsManager(answers, name)
      ? "Leave it empty to supply it from your secrets manager: setup marks it in secrets.env."
      : undefined,
    file !== "" && value === ""
      ? `Now read from the file ${file}. A value entered here replaces that file.`
      : undefined,
  ].filter(Boolean);
  const shared = {
    "data-invalid": error ? "" : undefined,
    "data-setting": name,
  };
  const help = <FieldHint hint={notes.join(" ")} error={error} />;
  const title = setting.title;
  const keep = (next: string) => setVariable(name, next === setting.defaultValue ? "" : next);

  if (isSwitch(setting)) {
    return (
      <wa-switch
        {...shared}
        checked={(value || setting.defaultValue) === "true"}
        onChange={(event) => keep(inputChecked(event) ? "true" : "false")}
      >
        {title}
        {help}
      </wa-switch>
    );
  }
  if (setting.options.length > 0) {
    return (
      <wa-select
        {...shared}
        label={title}
        value={value || setting.defaultValue}
        placeholder="Not set"
        withClear={setting.defaultValue === ""}
        onChange={(event) => keep(inputValue(event))}
      >
        {setting.options.map((option) => (
          <wa-option key={option} value={option}>
            {option}
          </wa-option>
        ))}
        {help}
      </wa-select>
    );
  }
  return (
    <wa-input
      {...shared}
      label={title}
      type={setting.secret ? "password" : "text"}
      passwordToggle={setting.secret}
      autocomplete={setting.secret ? "new-password" : "off"}
      autocapitalize="off"
      spellcheck={false}
      inputmode={NUMERIC.test(name) ? "numeric" : undefined}
      required={requiredNames(answers).includes(name)}
      placeholder={setting.example || setting.defaultValue}
      value={value}
      onInput={(event) => setVariable(name, inputValue(event))}
    >
      {help}
    </wa-input>
  );
}
