import { faLock } from "@fortawesome/sharp-regular-svg-icons/faLock";
import type { ReactNode } from "react";
import { EmptyState, Section } from "~/ui/Page";

export function InstanceAdminOnly({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Section>
      <EmptyState icon={faLock} title={title}>
        {children}
      </EmptyState>
    </Section>
  );
}
