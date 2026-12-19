import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/combobox/combobox.js";
import type WaCombobox from "@awesome.me/webawesome-pro/dist/components/combobox/combobox.js";
import {
  callUnaryMethod,
  useInfiniteQuery,
  useMutation,
  useTransport,
} from "@connectrpc/connect-query";
import { faUserPlus } from "@fortawesome/sharp-regular-svg-icons/faUserPlus";
import { faUsers } from "@fortawesome/sharp-regular-svg-icons/faUsers";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useEffect, useState } from "react";
import { Link } from "react-router";
import { lastSegment } from "~/api/names";
import { errorReason } from "~/api/transport";
import { useProject, useRefresh } from "~/dashboard/context";
import { plural } from "~/data/format";
import { USER_GROUP_LIMIT } from "~/data/groups";
import { LoadMore, byPageToken } from "~/data/paging";
import { selectedList } from "~/data/params";
import { ProjectGroupService } from "~/gen/emailauthn/admin/v1/group_service_pb";
import { ProjectUserService } from "~/gen/emailauthn/admin/v1/user_service_pb";
import type { Group } from "~/gen/emailauthn/v1/group_pb";
import { Dialog } from "~/ui/Dialog";
import { Failure } from "~/ui/Failure";
import { EmptyState, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";
import { UserStatus } from "~/ui/UserStatus";

const MAX_PER_CALL = 100;

function AddGroupMembers({
  open,
  group,
  onClose,
}: {
  open: boolean;
  group: Group;
  onClose: () => void;
}) {
  const { project } = useProject();
  const transport = useTransport();
  const refresh = useRefresh();
  const [users, setUsers] = useState<string[]>([]);
  const add = useMutation(ProjectGroupService.method.addProjectGroupMembers, {
    onSuccess: async (response) => {
      await refresh();
      onClose();
      toast.success(
        `${group.displayName} now has ${plural(response.group?.memberCount ?? 0, "group member")}. A new group member's tokens carry the group from their next refresh.`,
      );
    },
  });
  const resetAdd = add.reset;
  useEffect(() => {
    if (open) return;
    setUsers([]);
    resetAdd();
  }, [open, resetAdd]);

  const search: WaCombobox["dataSource"] = async ({ query, signal }) => {
    const page = await callUnaryMethod(
      transport,
      ProjectUserService.method.listProjectUsers,
      { parent: project.name, pageSize: 20, emailContains: query },
      { signal },
    );
    return page.users.map((user) => ({ value: user.name, label: user.email }));
  };
  const overCap =
    errorReason(add.error) === "LIMIT_REACHED"
      ? `One of these users is already in ${USER_GROUP_LIMIT} groups, the most a user can be in. Remove them from another group first, or leave them out.`
      : undefined;

  return (
    <Dialog label={`Add group members to ${group.displayName}`} open={open} onClose={onClose}>
      <div className="flex min-h-64 flex-col gap-4">
        {open && (
          <wa-combobox
            label="Users"
            placeholder="Search by email"
            hint="Type part of an address, then pick each user to add. Someone already in the group stays in it."
            multiple
            with-clear
            max-options-visible={0}
            dataSource={search}
            onChange={(event) => setUsers(selectedList(event).slice(0, MAX_PER_CALL))}
          >
            <span slot="no-results">No user&rsquo;s address contains that.</span>
            <span slot="empty">This project has no users yet.</span>
            <span slot="error">The users could not be loaded. Try again.</span>
          </wa-combobox>
        )}
        <Failure error={add.error} message={overCap} />
      </div>
      <wa-button slot="footer" appearance="outlined" onClick={onClose}>
        Cancel
      </wa-button>
      <wa-button
        slot="footer"
        variant="brand"
        loading={add.isPending}
        disabled={users.length === 0}
        onClick={() => add.mutate({ group: group.name, users })}
      >
        {users.length === 0 ? "Add group members" : `Add ${plural(users.length, "group member")}`}
      </wa-button>
    </Dialog>
  );
}

export function GroupMembers({ group }: { group: Group }) {
  const { project, canDevelop } = useProject();
  const refresh = useRefresh();
  const [adding, setAdding] = useState(false);
  const users = useInfiniteQuery(
    ProjectUserService.method.listProjectUsers,
    { parent: project.name, pageSize: 50, pageToken: "", group: group.name },
    byPageToken,
  );
  const remove = useMutation(ProjectGroupService.method.removeProjectGroupMembers, {
    onSuccess: async () => {
      await refresh();
      toast.success("Group member removed. Their tokens lose the group at the next refresh.");
    },
    onError: (error) => toast.error(error),
  });
  const addButton = canDevelop && (
    <wa-button size="s" appearance="outlined" onClick={() => setAdding(true)}>
      <FontAwesomeIcon slot="start" icon={faUserPlus} />
      Add group members
    </wa-button>
  );

  return (
    <Section
      title="Group members"
      description={
        group.memberCount > 0 ? `${plural(group.memberCount, "user")} in this group.` : undefined
      }
      flush
      actions={addButton}
    >
      <QueryView query={users}>
        {(data) => {
          const rows = data.pages.flatMap((page) => page.users);
          if (rows.length === 0) {
            return (
              <EmptyState icon={faUsers} title="No group members yet" action={addButton}>
                Add users here, or pass the group when your backend creates a user. Until then the
                group changes nothing.
              </EmptyState>
            );
          }
          return (
            <>
              <Table label="Group members">
                <thead>
                  <tr>
                    <Th>Email</Th>
                    <Th>Status</Th>
                    <Th>Last sign-in</Th>
                    <ThActions />
                  </tr>
                </thead>
                <tbody>
                  {rows.map((user) => (
                    <Row key={user.name}>
                      <Td>
                        <Link
                          to={`../users/${lastSegment(user.name)}`}
                          className="block max-w-80 font-medium wrap-break-word hover:underline"
                        >
                          {user.email}
                        </Link>
                      </Td>
                      <Td>
                        <UserStatus user={user} />
                      </Td>
                      <Td>
                        <Time value={user.lastSignInTime} fallback="Never" />
                      </Td>
                      <Td className="text-right">
                        {canDevelop && (
                          <wa-button
                            size="s"
                            appearance="outlined"
                            loading={remove.isPending && remove.variables.users?.[0] === user.name}
                            disabled={remove.isPending}
                            onClick={() => remove.mutate({ group: group.name, users: [user.name] })}
                          >
                            <span className="sr-only">Remove {user.email}</span>
                            <span aria-hidden="true">Remove</span>
                          </wa-button>
                        )}
                      </Td>
                    </Row>
                  ))}
                </tbody>
              </Table>
              <LoadMore query={users} />
            </>
          );
        }}
      </QueryView>
      <AddGroupMembers open={adding} group={group} onClose={() => setAdding(false)} />
    </Section>
  );
}
