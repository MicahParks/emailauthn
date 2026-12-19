import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { faArrowLeft } from "@fortawesome/sharp-regular-svg-icons/faArrowLeft";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { isUnanswerable } from "~/api/transport";
import { EmptyState, Section } from "./Page";
import { QueryView, type QueryState } from "./Query";

export function ResourcePage<T>({
  to,
  label,
  query,
  rows,
  missing,
  children,
}: {
  to: string;
  label: string;
  query: QueryState<T>;
  rows?: number;
  missing: { icon: IconDefinition; title: string; back: string; text: string };
  children: (data: T) => ReactNode;
}) {
  return (
    <>
      <Link
        to={to}
        className="mb-3 inline-flex items-center gap-2 text-sm font-medium text-quiet hover:text-body"
      >
        <FontAwesomeIcon icon={faArrowLeft} className="size-3.5" />
        {label}
      </Link>
      {!query.data && isUnanswerable(query.error) ? (
        <Section>
          <EmptyState
            icon={missing.icon}
            title={missing.title}
            action={
              <Link to={to} className="font-medium text-brand-text hover:underline">
                {missing.back}
              </Link>
            }
          >
            {missing.text}
          </EmptyState>
        </Section>
      ) : (
        <QueryView query={query} rows={rows}>
          {children}
        </QueryView>
      )}
    </>
  );
}
