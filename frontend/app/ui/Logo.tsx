import logo from "./logo.json";

function LogoMark({ className = "" }: { className?: string }) {
  return (
    <svg
      viewBox={`0 0 ${logo.width} ${logo.height}`}
      fill="none"
      stroke="currentColor"
      strokeWidth={logo.mark.stroke}
      className={`h-[1em] shrink-0 overflow-visible ${className}`}
      aria-hidden="true"
    >
      <path d={logo.mark.envelope} />
      <path d={logo.mark.key} className="stroke-key" />
    </svg>
  );
}

export function Logo({
  className = "",
  compact = false,
}: {
  className?: string;
  compact?: boolean;
}) {
  return (
    <span className={`inline-flex items-center gap-[0.6em] font-semibold ${className}`}>
      <LogoMark />
      <span className={compact ? "max-[26rem]:hidden" : ""}>EmailAuthn</span>
    </span>
  );
}
