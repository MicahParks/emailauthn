import type { ReactNode } from "react";

const WRAPS = {
  anywhere: "wrap-anywhere",
  all: "break-all",
  never: "whitespace-nowrap",
};

export function Code({
  wrap,
  className,
  children,
}: {
  wrap?: keyof typeof WRAPS;
  className?: string;
  children: ReactNode;
}) {
  const classes = ["font-mono text-[0.8125rem]", wrap && WRAPS[wrap], className].filter(Boolean);
  return <code className={classes.join(" ")}>{children}</code>;
}
