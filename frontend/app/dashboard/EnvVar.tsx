import type { ReactNode } from "react";
import { Code } from "~/ui/Code";

export function EnvVar({ children }: { children: ReactNode }) {
  return <Code wrap="anywhere">{children}</Code>;
}
