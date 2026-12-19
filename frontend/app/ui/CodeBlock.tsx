import "@awesome.me/webawesome-pro/dist/components/copy-button/copy-button.js";

export function prettyJson(text: string): string {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return text;
  }
}

export function CodeBlock({
  code,
  label,
  wrap = false,
}: {
  code: string;
  label: string;
  wrap?: boolean;
}) {
  return (
    <div className="flex min-w-0 items-start well">
      <pre
        tabIndex={0}
        aria-label={label}
        className={`max-h-80 min-w-0 flex-1 overflow-auto p-3 font-mono text-[0.8125rem] leading-relaxed ${wrap ? "wrap-anywhere whitespace-pre-wrap" : ""}`}
      >
        <code>{code}</code>
      </pre>
      <wa-copy-button className="m-0.5 shrink-0" value={code} copy-label={`Copy ${label}`} />
    </div>
  );
}
