import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faUserGroup } from "@fortawesome/sharp-regular-svg-icons/faUserGroup";
import { faUserPlus } from "@fortawesome/sharp-regular-svg-icons/faUserPlus";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { roleLabels, useAccount, useProject, useRefresh } from "~/dashboard/context";
import { MemberRole, type Member } from "~/gen/emailauthn/admin/v1/member_pb";
import { MemberService } from "~/gen/emailauthn/admin/v1/member_service_pb";
import { grantableRoles, useAddMember } from "~/project/AddMember";
import { useDepart } from "~/project/depart";
import { Invitations } from "~/project/Invitations";
import { PAGE_DOCS } from "~/site";
import { Confirm } from "~/ui/Confirm";
import { isStale, useChangedElsewhere } from "~/ui/Failure";
import { EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

export default function ProjectTeam() {
  const { project, isAdmin, isOwner } = useProject();
  const account = useAccount();
  const refresh = useRefresh();
  const depart = useDepart();
  const ownEmail = account.data?.account?.email ?? "";
  const adding = useAddMember();
  const [removing, setRemoving] = useState<Member | null>(null);
  const [leaving, setLeaving] = useState(false);
  const changed = useChangedElsewhere("This member");

  const members = useQuery(MemberService.method.listMembers, { parent: project.name });

  const changeRole = useMutation(MemberService.method.updateMember, {
    onSuccess: async (response) => {
      await refresh();
      const member = response.member;
      if (member) toast.success(`${member.email} now has the ${roleLabels[member.role]} role.`);
    },
    onError: changed.onError,
  });
  const remove = useMutation(MemberService.method.deleteMember, {
    onSuccess: async () => {
      await refresh();
      setRemoving(null);
      toast.success("Member removed. Their access ended immediately.");
    },
    onError: (error) => {
      setRemoving(null);
      changed.onError(error);
      if (!isStale(error)) void refresh();
    },
  });
  const leave = useMutation(MemberService.method.deleteMember, {
    onSuccess: async () => {
      await depart();
      toast.success(`You left ${project.displayName}.`);
    },
    onError: (error) => {
      setLeaving(false);
      changed.onError(error);
    },
  });

  const memberList = members.data?.members ?? [];
  const own = memberList.find((member) => member.email === ownEmail);
  const grantable = grantableRoles(isOwner);
  const mayEdit = (member: Member) => isAdmin && (isOwner || member.role !== MemberRole.OWNER);
  const addButton = isAdmin && (
    <wa-button variant="brand" onClick={adding.open}>
      <FontAwesomeIcon slot="start" icon={faUserPlus} />
      Add member
    </wa-button>
  );

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.team}
        title="Team"
        description="The people who can open this project, and what each of them may change."
        actions={addButton}
      />

      {changed.notice}

      <Section
        title="Members"
        description="An instance admin opens every project as an owner without being listed here."
        flush
      >
        <QueryView query={members}>
          {(data) =>
            data.members.length === 0 ? (
              <EmptyState icon={faUserGroup} title="No members yet" action={addButton}>
                Add someone by their email address and choose what they may change in this project.
              </EmptyState>
            ) : (
              <Table label="Members">
                <thead>
                  <tr>
                    <Th>Email</Th>
                    <Th>Name</Th>
                    <Th>Role</Th>
                    <Th>Joined</Th>
                    <ThActions />
                  </tr>
                </thead>
                <tbody>
                  {data.members.map((member) => (
                    <Row key={member.name}>
                      <Td>
                        <span className="flex flex-wrap items-center gap-2">
                          <span className="font-medium">{member.email}</span>
                          {member.email === ownEmail && (
                            <wa-badge variant="neutral" appearance="filled">
                              You
                            </wa-badge>
                          )}
                        </span>
                      </Td>
                      <Td className="whitespace-nowrap">
                        {member.displayName || <span className="text-quiet">—</span>}
                      </Td>
                      <Td>
                        {mayEdit(member) ? (
                          <wa-select
                            label={`Role of ${member.email}`}
                            size="s"
                            className="w-36"
                            value={String(member.role)}
                            data-label-hidden
                            disabled={changeRole.isPending}
                            onChange={(event) => {
                              const select = event.target as HTMLSelectElement;
                              const next = Number(select.value) as MemberRole;
                              if (next === member.role) return;
                              changeRole.mutate(
                                {
                                  member: { name: member.name, role: next, etag: member.etag },
                                  updateMask: { paths: ["role"] },
                                },
                                {
                                  onError: () => {
                                    select.value = String(member.role);
                                  },
                                },
                              );
                            }}
                          >
                            {grantable.map(([value]) => (
                              <wa-option key={value} value={String(value)}>
                                {roleLabels[value]}
                              </wa-option>
                            ))}
                          </wa-select>
                        ) : (
                          roleLabels[member.role]
                        )}
                      </Td>
                      <Td>
                        <Time value={member.createTime} />
                      </Td>
                      <Td className="text-right">
                        {mayEdit(member) && member.email !== ownEmail && (
                          <wa-button
                            size="s"
                            appearance="outlined"
                            variant="danger"
                            onClick={() => setRemoving(member)}
                          >
                            Remove
                          </wa-button>
                        )}
                      </Td>
                    </Row>
                  ))}
                </tbody>
              </Table>
            )
          }
        </QueryView>
      </Section>

      <Invitations />

      {own && (
        <Section
          title="Leave project"
          description="You lose access to it immediately. An admin can invite you back."
        >
          <wa-button appearance="outlined" variant="danger" onClick={() => setLeaving(true)}>
            Leave project
          </wa-button>
        </Section>
      )}

      {adding.dialog}

      <Confirm
        open={removing !== null}
        title="Remove this member?"
        confirmLabel="Remove member"
        danger
        pending={remove.isPending}
        onConfirm={() => removing && remove.mutate({ name: removing.name, etag: removing.etag })}
        onClose={() => setRemoving(null)}
      >
        <strong className="font-medium">{removing?.email}</strong> loses access to this project
        immediately. You can invite them again later.
      </Confirm>

      <Confirm
        open={leaving}
        title={`Leave ${project.displayName}?`}
        confirmLabel="Leave project"
        danger
        pending={leave.isPending}
        onConfirm={() => own && leave.mutate({ name: own.name, etag: own.etag })}
        onClose={() => setLeaving(false)}
      >
        You lose access to this project immediately. To come back, an admin has to invite you again.
      </Confirm>
    </>
  );
}
