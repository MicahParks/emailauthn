import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useMutation } from "@connectrpc/connect-query";
import { faFolders } from "@fortawesome/sharp-regular-svg-icons/faFolders";
import { faRightFromBracket } from "@fortawesome/sharp-regular-svg-icons/faRightFromBracket";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import type { FormEvent } from "react";
import { Link } from "react-router";
import { lastSegment } from "~/api/names";
import { AccessTokens } from "~/dashboard/AccessTokens";
import { Connections } from "~/dashboard/Connections";
import {
  roleLabels,
  useAccount,
  useInstanceAdmin,
  useProjects,
  useRefresh,
  useSignOut,
} from "~/dashboard/context";
import { DeleteAccount } from "~/dashboard/DeleteAccount";
import { projectPath } from "~/dashboard/nav";
import { TwoStep } from "~/dashboard/TwoStep";
import { LoadMore } from "~/data/paging";
import { AccountService } from "~/gen/emailauthn/dashboard/v1/account_service_pb";
import { useDraft } from "~/settings/draft";
import { PAGE_DOCS } from "~/site";
import { Failure } from "~/ui/Failure";
import { inputValue } from "~/ui/form";
import { EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { toast } from "~/ui/toast";

export default function AccountPage() {
  const account = useAccount();
  const refresh = useRefresh();
  const signOut = useSignOut();
  const email = account.data?.account?.email ?? "";
  const savedName = account.data?.account?.displayName ?? "";
  const instanceAdmin = useInstanceAdmin();
  const memberships = useProjects();
  const projects = memberships.projects ?? [];
  const draft = useDraft({ displayName: savedName });
  const name = draft.value.displayName;

  const update = useMutation(AccountService.method.updateAccount, {
    onMutate: () => draft.value,
    onSuccess: async (_response, _request, sent) => {
      await refresh();
      draft.settle(sent);
      toast.success("Display name saved.");
    },
  });

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (update.isPending) return;
    update.mutate({ account: { displayName: name }, updateMask: { paths: ["display_name"] } });
  };

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.account}
        title="Account"
        description="Your name, how you sign in, the projects you can open, and what may act as you: access tokens and connected agents."
        actions={
          <wa-button
            appearance="outlined"
            loading={signOut.isPending}
            onClick={() => signOut.mutate({})}
          >
            <FontAwesomeIcon slot="start" icon={faRightFromBracket} />
            Sign out
          </wa-button>
        }
      />

      <Section title="Profile">
        <form onSubmit={submit} className="flex max-w-md flex-col gap-4">
          <wa-input
            label="Email"
            type="email"
            appearance="filled"
            readonly
            value={email}
            hint="The address is your identity. To change it, invite the new address to your projects and remove the old one."
          />
          <wa-input
            label="Display name"
            hint="Shown to teammates beside your email."
            maxlength={100}
            value={name}
            onInput={(event) => draft.set({ displayName: inputValue(event) })}
          />
          <Failure error={update.error} />
          <div>
            <wa-button
              type="submit"
              variant="brand"
              loading={update.isPending}
              disabled={name.trim() === savedName}
            >
              Save name
            </wa-button>
          </div>
        </form>
      </Section>

      <TwoStep credentials={account.data?.credentials} instanceAdmin={instanceAdmin} />

      <Section
        title="Projects"
        description={instanceAdmin && "As an instance admin you act as owner of every project."}
        flush
      >
        <QueryView query={memberships.query} rows={2}>
          {() =>
            projects.length === 0 ? (
              <EmptyState
                icon={faFolders}
                title="You are not in a project yet"
                action={
                  <Link to="/dashboard" className="font-medium text-brand-text hover:underline">
                    Go to projects
                  </Link>
                }
              />
            ) : (
              <ul className="divide-y divide-line">
                {projects.map((project) => (
                  <li key={project.name}>
                    <Link
                      to={projectPath(lastSegment(project.name))}
                      className="flex items-center justify-between gap-4 px-5 py-3 text-sm hover:bg-lowered"
                    >
                      <span className="min-w-0 truncate font-medium">{project.displayName}</span>
                      <span className="shrink-0 text-quiet">{roleLabels[project.role]}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            )
          }
        </QueryView>
        <LoadMore query={memberships.query} />
      </Section>

      <AccessTokens account={account.data?.account?.name ?? ""} />

      <Connections />

      <DeleteAccount email={email} instanceAdmin={instanceAdmin} />
    </>
  );
}
