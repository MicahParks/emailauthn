import { useEffect, useState } from "react";

const action = "text-xs text-quiet underline-offset-4 hover:text-body hover:underline";

export function PageActions({ twin }: { twin: string }) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");

  useEffect(() => {
    if (state === "idle") return;
    const timeout = setTimeout(() => setState("idle"), 1500);
    return () => clearTimeout(timeout);
  }, [state]);

  const copy = async () => {
    try {
      const response = await fetch(twin);
      if (!response.ok) throw new Error(response.statusText);
      await navigator.clipboard.writeText(await response.text());
      setState("copied");
    } catch {
      setState("failed");
    }
  };

  return (
    <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-1">
      <button type="button" className={action} onClick={() => void copy()}>
        <span aria-live="polite">
          {state === "copied" ? "Copied" : state === "failed" ? "Copy failed" : "Copy as Markdown"}
        </span>
      </button>
      <a href={twin} className={action}>
        View as Markdown
      </a>
    </div>
  );
}
