import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faEnvelopeOpen } from "@fortawesome/sharp-regular-svg-icons/faEnvelopeOpen";
import { useState } from "react";
import { isPast } from "~/api/time";
import { roleLabels, useProject, useRefresh } from "~/dashboard/context";
import type { Invitation } from "~/gen/emailauthn/admin/v1/member_pb";
import { MemberService } from "~/gen/emailauthn/admin/v1/member_service_pb";
import { Confirm } from "~/ui/Confirm";
import { inputChecked } from "~/ui/form";
import { EmptyState, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

export function Invitations() {
  const { project, isAdmin } = useProject();
  const refresh = useRefresh();
  const [revoking, setRevoking] = useState<Invitation | null>(null);
  const [showExpired, setShowExpired] = useState(false);
  const invitations = useQuery(MemberService.method.listInvitations, {
    parent: project.name,
    showExpired,
  });
  const inviteAgain = useMutation(MemberService.method.createInvitation, {
    onSuccess: async (response) => {
      await refresh();
      toast.success(`Invited ${response.invitation?.email} again. The invitation lasts 7 days.`);
    },
    onError: (error) => toast.error(error),
  });
  const deleteInvitation = useMutation(MemberService.method.deleteInvitation, {
    onSuccess: async (_, request) => {
      await refresh();
      const expired = revoking?.name !== request.name;
      setRevoking(null);
      toast.success(expired ? "Invitation deleted." : "Invitation revoked.");
    },
    onError: (error) => {
      setRevoking(null);
      toast.error(error);
      void refresh();
    },
  });

  return (
    <>
      <Section
        title="Invitations"
        description="An invitee signs in with the invited address to accept. An invitation lasts 7 days, and an expired one is kept for 30 more."
        flush
        actions={
          <wa-switch
            size="s"
            checked={showExpired}
            onChange={(event) => setShowExpired(inputChecked(event))}
          >
            Show expired
          </wa-switch>
        }
      >
        <QueryView query={invitations} rows={2}>
          {(data) =>
            data.invitations.length === 0 ? (
              <EmptyState
                icon={faEnvelopeOpen}
                title={showExpired ? "No invitations" : "No invitations waiting"}
              >
                Adding a member whose address has no account yet invites them instead. The
                invitation waits here until they accept it.
              </EmptyState>
            ) : (
              <Table label="Invitations">
                <thead>
                  <tr>
                    <Th>Email</Th>
                    <Th>Role</Th>
                    <Th>Invited by</Th>
                    <Th>Expires</Th>
                    <ThActions />
                  </tr>
                </thead>
                <tbody>
                  {data.invitations.map((invitation) => {
                    const expired = isPast(invitation.expireTime);
                    return (
                      <Row key={invitation.name}>
                        <Td className="font-medium">{invitation.email}</Td>
                        <Td>{roleLabels[invitation.role]}</Td>
                        <Td>
                          {invitation.inviterEmail || (
                            <span className="text-quiet">Deleted account</span>
                          )}
                        </Td>
                        <Td>
                          <span className="flex flex-wrap items-center gap-2">
                            {expired && (
                              <wa-badge variant="warning" appearance="outlined">
                                Expired
                              </wa-badge>
                            )}
                            <Time value={invitation.expireTime} />
                          </span>
                        </Td>
                        <Td className="text-right">
                          {isAdmin &&
                            (expired ? (
                              <span className="flex justify-end gap-2">
                                <wa-button
                                  size="s"
                                  appearance="outlined"
                                  loading={
                                    inviteAgain.isPending &&
                                    inviteAgain.variables?.invitation?.email === invitation.email
                                  }
                                  disabled={inviteAgain.isPending || deleteInvitation.isPending}
                                  onClick={() =>
                                    inviteAgain.mutate({
                                      parent: project.name,
                                      invitation: {
                                        email: invitation.email,
                                        role: invitation.role,
                                      },
                                    })
                                  }
                                >
                                  Invite again
                                </wa-button>
                                <wa-button
                                  size="s"
                                  appearance="outlined"
                                  disabled={inviteAgain.isPending || deleteInvitation.isPending}
                                  onClick={() => deleteInvitation.mutate({ name: invitation.name })}
                                >
                                  Delete
                                </wa-button>
                              </span>
                            ) : (
                              <wa-button
                                size="s"
                                appearance="outlined"
                                variant="danger"
                                onClick={() => setRevoking(invitation)}
                              >
                                Revoke
                              </wa-button>
                            ))}
                        </Td>
                      </Row>
                    );
                  })}
                </tbody>
              </Table>
            )
          }
        </QueryView>
      </Section>

      <Confirm
        open={revoking !== null}
        title="Revoke this invitation?"
        confirmLabel="Revoke invitation"
        danger
        pending={deleteInvitation.isPending}
        onConfirm={() => revoking && deleteInvitation.mutate({ name: revoking.name })}
        onClose={() => setRevoking(null)}
      >
        <strong className="font-medium">{revoking?.email}</strong> can no longer join with it. You
        can send a new one at any time.
      </Confirm>
    </>
  );
}
