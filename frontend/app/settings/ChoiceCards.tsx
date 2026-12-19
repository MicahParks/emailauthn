import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/card/card.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import type { ReactNode } from "react";
import { inputValue } from "~/ui/form";

export type Choice<T> = {
  value: T;
  title: string;
  description: string;
  badge?: string;
  art?: ReactNode;
  disabled?: boolean;
};

export function ChoiceCards<T extends string | number>({
  label,
  value,
  choices,
  columns,
  disabled = false,
  onChange,
}: {
  label: string;
  value: T | undefined;
  choices: Choice<T>[];
  columns: string;
  disabled?: boolean;
  onChange: (value: T) => void;
}) {
  const choose = (raw: string) => {
    const choice = choices.find((other) => String(other.value) === raw);
    if (choice && !disabled && !choice.disabled && choice.value !== value) onChange(choice.value);
  };
  return (
    <wa-radio-group
      label={label}
      value={value === undefined ? "" : String(value)}
      disabled={disabled}
      onChange={(event) => choose(inputValue(event))}
    >
      <div className={`grid w-full gap-3 ${columns}`}>
        {choices.map((choice) => (
          <wa-card
            key={choice.value}
            className={disabled || choice.disabled ? "w-full" : "w-full cursor-pointer"}
            style={{ "--spacing": "var(--wa-space-m)" }}
            onClick={() => choose(String(choice.value))}
          >
            <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:gap-4">
              {choice.art}
              <div className="flex min-w-0 flex-col gap-1">
                <wa-radio className="m-0" value={String(choice.value)} disabled={choice.disabled}>
                  <span className="font-medium">{choice.title}</span>
                  {choice.badge && (
                    <wa-badge className="ml-2" variant="brand" appearance="filled">
                      {choice.badge}
                    </wa-badge>
                  )}
                </wa-radio>
                <p className="text-sm text-pretty text-quiet">{choice.description}</p>
              </div>
            </div>
          </wa-card>
        ))}
      </div>
    </wa-radio-group>
  );
}
