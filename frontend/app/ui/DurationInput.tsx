import "@awesome.me/webawesome-pro/dist/components/number-input/number-input.js";
import type { Duration } from "@bufbuild/protobuf/wkt";
import { inputValue } from "./form";

const unitSeconds = { minutes: 60, days: 86_400 };

type DurationUnit = keyof typeof unitSeconds;

export function durationUnits(duration: Duration | undefined, unit: DurationUnit): string {
  const units = Number(duration?.seconds ?? 0n) / unitSeconds[unit];
  return String(Math.round(units * 100) / 100);
}

export function unitsDuration(text: string, unit: DurationUnit) {
  return { seconds: BigInt(Math.round(Number(text) * unitSeconds[unit])), nanos: 0 };
}

export function DurationInput({
  label,
  hint,
  unit,
  value,
  min,
  max,
  disabled = false,
  onChange,
}: {
  label: string;
  hint: string;
  unit: DurationUnit;
  value: string;
  min: number;
  max: number;
  disabled?: boolean;
  onChange: (value: string) => void;
}) {
  return (
    <wa-number-input
      label={label}
      hint={hint}
      min={min}
      max={max}
      required
      disabled={disabled}
      value={value}
      onInput={(event) => onChange(inputValue(event))}
    >
      <span slot="end" className="text-sm text-quiet">
        {unit}
      </span>
    </wa-number-input>
  );
}
