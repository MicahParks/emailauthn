import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useInfiniteQuery, useMutation } from "@connectrpc/connect-query";
import { faEnvelopeCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faEnvelopeCircleCheck";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import { byPageToken, LoadMore } from "~/data/paging";
import { SuppressionReason, type Suppression } from "~/gen/emailauthn/admin/v1/email_message_pb";
import { EmailMessageService } from "~/gen/emailauthn/admin/v1/email_message_service_pb";
import { Confirm } from "~/ui/Confirm";
import { Failure } from "~/ui/Failure";
import { FilterBar, FilterSearch, NoMatch } from "~/ui/Filter";
import { FormDialog } from "~/ui/FormDialog";
import { inputValue } from "~/ui/form";
import { EmptyState, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

const reasons: Partial<Record<SuppressionReason, { label: string; meaning: string }>> = {
  [SuppressionReason.BOUNCE]: { label: "Bounce", meaning: "An email to it bounced for good." },
  [SuppressionReason.COMPLAINT]: { label: "Complaint", meaning: "An email was reported as spam." },
  [SuppressionReason.MANUAL]: { label: "Manual", meaning: "Added by a member." },
};

export function Suppressions({ project }: { project: string }) {
  const { isAdmin } = useProject();
  const refresh = useRefresh();
  const [search, setSearch] = useState("");
  const [adding, setAdding] = useState(false);
  const [email, setEmail] = useState("");
  const [removing, setRemoving] = useState<Suppression | null>(null);

  const list = useInfiniteQuery(
    EmailMessageService.method.listSuppressions,
    { parent: project, pageSize: 25, emailContains: search, pageToken: "" },
    byPageToken,
  );
  const create = useMutation(EmailMessageService.method.createSuppression, {
    onSuccess: async (response) => {
      await refresh();
      setAdding(false);
      setEmail("");
      toast.success(`${response.suppression?.email} will not be emailed.`);
    },
  });
  const remove = useMutation(EmailMessageService.method.deleteSuppression, {
    onSuccess: async () => {
      await refresh();
      toast.success(`${removing?.email} can be emailed again.`);
      setRemoving(null);
    },
    onError: (error) => toast.error(error),
  });
  const addButton = isAdmin && (
    <wa-button size="s" appearance="outlined" onClick={() => setAdding(true)}>
      <FontAwesomeIcon slot="start" icon={faPlus} />
      Add address
    </wa-button>
  );

  return (
    <Section
      title="Suppression list"
      description="Addresses this project no longer emails. A suppressed address cannot sign in by email until it is removed."
      flush
    >
      <FilterBar>
        <FilterSearch
          label="Search"
          placeholder="Address contains"
          value={search}
          onChange={setSearch}
        />
        {addButton}
      </FilterBar>
      <QueryView query={list}>
        {(data) => {
          const suppressions = data.pages.flatMap((page) => page.suppressions);
          if (suppressions.length === 0) {
            return search === "" ? (
              <EmptyState icon={faEnvelopeCircleCheck} title="No suppressed addresses">
                An address lands here when an email to it bounces for good or its owner reports the
                email as spam. You can also add one yourself.
              </EmptyState>
            ) : (
              <NoMatch
                title="No address matches"
                clearLabel="Clear the search"
                onClear={() => setSearch("")}
              >
                No suppressed address contains “{search}”.
              </NoMatch>
            );
          }
          return (
            <>
              <Table label="Suppressed addresses">
                <thead>
                  <tr>
                    <Th>Address</Th>
                    <Th>Reason</Th>
                    <Th>Added</Th>
                    <ThActions />
                  </tr>
                </thead>
                <tbody>
                  {suppressions.map((suppression) => {
                    const reason = reasons[suppression.reason];
                    return (
                      <Row key={suppression.name}>
                        <Td>
                          <span className="block min-w-56 font-mono text-[0.8125rem] break-all">
                            {suppression.email}
                          </span>
                        </Td>
                        <Td>
                          <div className="flex items-center gap-2 whitespace-nowrap">
                            <wa-badge variant="neutral" appearance="filled-outlined">
                              {reason?.label ?? "Unknown"}
                            </wa-badge>
                            <span className="text-xs text-quiet">{reason?.meaning}</span>
                          </div>
                        </Td>
                        <Td>
                          <Time value={suppression.createTime} />
                        </Td>
                        <Td className="text-right">
                          {isAdmin && (
                            <wa-button
                              size="s"
                              appearance="outlined"
                              variant="danger"
                              onClick={() => setRemoving(suppression)}
                            >
                              Remove
                            </wa-button>
                          )}
                        </Td>
                      </Row>
                    );
                  })}
                </tbody>
              </Table>
              <LoadMore query={list} />
            </>
          );
        }}
      </QueryView>

      <FormDialog
        label="Suppress an address"
        open={adding}
        submitLabel="Suppress address"
        pending={create.isPending}
        gap="gap-4"
        onSubmit={() => create.mutate({ parent: project, suppression: { email } })}
        onClose={() => setAdding(false)}
      >
        <wa-input
          label="Email address"
          type="email"
          required
          placeholder="person@example.com"
          hint="EmailAuthn will not send to this address until you remove it from the list."
          value={email}
          onInput={(event) => setEmail(inputValue(event))}
        />
        <Failure error={create.error} />
      </FormDialog>

      <Confirm
        open={removing !== null}
        title="Remove this address?"
        confirmLabel="Remove from list"
        danger
        pending={remove.isPending}
        onConfirm={() => removing && remove.mutate({ name: removing.name })}
        onClose={() => setRemoving(null)}
      >
        <strong className="font-medium">{removing?.email}</strong> can be emailed again. If it
        bounced before, it will likely bounce again, which hurts your sending reputation.
      </Confirm>
    </Section>
  );
}
