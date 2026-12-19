import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faBan } from "@fortawesome/sharp-regular-svg-icons/faBan";
import { faUserSlash } from "@fortawesome/sharp-regular-svg-icons/faUserSlash";
import { faUserUnlock } from "@fortawesome/sharp-regular-svg-icons/faUserUnlock";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { useParams } from "react-router";
import { lastSegment } from "~/api/names";
import { useProject, useRefresh } from "~/dashboard/context";
import { ProjectUserService } from "~/gen/emailauthn/admin/v1/user_service_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { DeleteUser } from "~/project/DeleteUser";
import { UserAddresses } from "~/project/UserAddresses";
import { UserCredentials } from "~/project/UserCredentials";
import { UserEvents } from "~/project/UserEvents";
import { UserGroups } from "~/project/UserGroups";
import { UserProfile } from "~/project/UserProfile";
import { UserSessions } from "~/project/UserSessions";
import { PAGE_DOCS } from "~/site";
import { Confirm } from "~/ui/Confirm";
import { CopyValue } from "~/ui/CopyValue";
import { Definition, PageHeader, Section } from "~/ui/Page";
import { ResourcePage } from "~/ui/ResourcePage";
import { Moment } from "~/ui/Time";
import { toast } from "~/ui/toast";
import { UserStatus } from "~/ui/UserStatus";

function UserDetail({ user }: { user: User }) {
  const { canDevelop } = useProject();
  const refresh = useRefresh();
  const [blocking, setBlocking] = useState(false);
  const email = user.email;
  const setBlocked = useMutation(ProjectUserService.method.updateProjectUser, {
    onSuccess: async (response) => {
      await refresh();
      setBlocking(false);
      toast.success(
        response.user?.blocked
          ? "User blocked and signed out everywhere."
          : "User unblocked. They can sign in again.",
      );
    },
    onError: (error) => toast.error(error),
  });
  const block = (blocked: boolean) =>
    setBlocked.mutate({
      user: { name: user.name, blocked },
      updateMask: { paths: ["blocked"] },
    });

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.users}
        title={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span className="min-w-0 break-all">{email}</span>
            <span className="text-base font-normal tracking-normal">
              <UserStatus user={user} />
            </span>
          </span>
        }
        description={<CopyValue value={lastSegment(user.name)} label="user ID" />}
        actions={
          canDevelop &&
          (user.blocked ? (
            <wa-button
              appearance="outlined"
              loading={setBlocked.isPending}
              onClick={() => block(false)}
            >
              <FontAwesomeIcon slot="start" icon={faUserUnlock} />
              Unblock
            </wa-button>
          ) : (
            <wa-button appearance="outlined" onClick={() => setBlocking(true)}>
              <FontAwesomeIcon slot="start" icon={faBan} />
              Block
            </wa-button>
          ))
        }
      />

      <Section title="Details">
        <dl className="-my-3 divide-y divide-line">
          <Definition term="Created">
            <Moment value={user.createTime} />
          </Definition>
          <Definition term="Last sign-in">
            <Moment value={user.lastSignInTime} fallback="Never" />
          </Definition>
          <Definition term="External ID">
            {user.externalId ? (
              <CopyValue value={user.externalId} label="external ID" />
            ) : (
              <span className="text-quiet">None</span>
            )}
          </Definition>
        </dl>
      </Section>

      <UserAddresses user={user} />
      <UserCredentials user={user} />
      <UserGroups user={user} />
      <UserProfile user={user} />
      <UserSessions user={user} />
      <UserEvents user={user} />
      <DeleteUser user={user} />

      <Confirm
        open={blocking}
        title="Block this user?"
        confirmLabel="Block user"
        danger
        pending={setBlocked.isPending}
        onConfirm={() => block(true)}
        onClose={() => setBlocking(false)}
      >
        <strong className="font-medium">{email}</strong> cannot sign in or refresh a session while
        blocked. Blocking also ends every session they have now. You can unblock them later.
      </Confirm>
    </>
  );
}

export default function ProjectUser() {
  const { project } = useProject();
  const params = useParams();
  const user = useQuery(ProjectUserService.method.getProjectUser, {
    name: `${project.name}/users/${params.user}`,
  });

  return (
    <ResourcePage
      to="../users"
      label="Users"
      query={user}
      rows={5}
      missing={{
        icon: faUserSlash,
        title: "User not found",
        back: "Back to users",
        text: "No user with this ID exists in this project. They may have been deleted, or belong to another project.",
      }}
    >
      {(data) => data.user && <UserDetail key={data.user.name} user={data.user} />}
    </ResourcePage>
  );
}
