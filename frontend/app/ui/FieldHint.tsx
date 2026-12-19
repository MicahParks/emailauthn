import type { ReactNode } from "react";

export function FieldHint({ hint, error }: { hint?: ReactNode; error?: string }) {
  return (
    <span slot="hint">
      {hint}
      {error && (
        <span role="alert" className={`block text-danger-text ${hint ? "mt-1" : ""}`}>
          {error}
        </span>
      )}
    </span>
  );
}
