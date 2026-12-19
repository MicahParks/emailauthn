import "@awesome.me/webawesome-pro/dist/components/copy-button/copy-button.js";

export function CopyValue({
  value,
  label,
  wrap = false,
}: {
  value: string;
  label: string;
  wrap?: boolean;
}) {
  return (
    <span className="inline-flex max-w-full items-center gap-1 well py-0.5 pr-0.5 pl-3">
      <code className={`min-w-0 font-mono text-[0.8125rem] ${wrap ? "break-all" : "truncate"}`}>
        {value}
      </code>
      <wa-copy-button className="shrink-0" value={value} copy-label={`Copy ${label}`} />
    </span>
  );
}
