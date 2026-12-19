import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import type { ReactNode } from "react";
import { inputValue } from "./form";

export function Segmented<T extends string>({
  label,
  value,
  choices,
  size,
  hint,
  disabled,
  labelHidden,
  className,
  onChange,
}: {
  label: string;
  value: T;
  choices: [T, ReactNode][];
  size?: "s";
  hint?: string;
  disabled?: boolean;
  labelHidden?: boolean;
  className?: string;
  onChange: (value: T) => void;
}) {
  return (
    <wa-radio-group
      className={className}
      label={label}
      hint={hint}
      orientation="horizontal"
      size={size}
      disabled={disabled}
      value={value}
      data-label-hidden={labelHidden || undefined}
      onChange={(event) => onChange(inputValue(event) as T)}
    >
      {choices.map(([choice, text]) => (
        <wa-radio key={choice} appearance="button" value={choice}>
          {text}
        </wa-radio>
      ))}
    </wa-radio-group>
  );
}
