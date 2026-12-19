import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useMutation } from "@connectrpc/connect-query";
import { faArrowRight } from "@fortawesome/sharp-regular-svg-icons/faArrowRight";
import { faEnvelopeOpen } from "@fortawesome/sharp-regular-svg-icons/faEnvelopeOpen";
import { faFolderPlus } from "@fortawesome/sharp-regular-svg-icons/faFolderPlus";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { lastSegment } from "~/api/names";
import { BootstrapTokenWarning } from "~/dashboard/BootstrapToken";
import {
  roleLabels,
  useAccount,
  useInstanceAdmin,
  useLocalMode,
  useProjects,
  useRefresh,
} from "~/dashboard/context";
import { EXAMPLE_PROJECT, ExampleProject, useExampleProject } from "~/dashboard/ExampleProject";
import { projectPath } from "~/dashboard/nav";
import { LoadMore } from "~/data/paging";
import { MemberService } from "~/gen/emailauthn/admin/v1/member_service_pb";
import { InvitationService } from "~/gen/emailauthn/dashboard/v1/invitation_service_pb";
import { ProjectService } from "~/gen/emailauthn/dashboard/v1/project_service_pb";
import { FormDialog } from "~/ui/FormDialog";
import { Failure } from "~/ui/Failure";
import { inputValue } from "~/ui/form";
import { EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";
import { PAGE_DOCS } from "~/site";

export default function Projects() {
  const account = useAccount();
  const { query, projects } = useProjects();
  const navigate = useNavigate();
  const refresh = useRefresh();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const instanceAdmin = useInstanceAdmin();
  const invitations = account.data?.invitations ?? [];
  const local = useLocalMode() !== undefined;
  const example = useExampleProject();

  const create = useMutation(ProjectService.method.createProject, {
    onSuccess: async (response) => {
      await refresh();
      setOpen(false);
      setName("");
      navigate(projectPath(lastSegment(response.project?.name ?? "")));
    },
  });
  const accept = useMutation(InvitationService.method.acceptInvitation, {
    onSuccess: async (response) => {
      await refresh();
      navigate(projectPath(lastSegment(response.project?.name ?? "")));
    },
    onError: (error) => toast.error(error),
  });
  const decline = useMutation(MemberService.method.deleteInvitation, {
    onSuccess: refresh,
    onError: (error) => toast.error(error),
  });

  const submit = () => {
    create.mutate({ project: { displayName: name } });
  };
  const openNew = () => {
    create.reset();
    setOpen(true);
  };
  const newButton = instanceAdmin && (
    <wa-button variant="brand" onClick={openNew}>
      <FontAwesomeIcon slot="start" icon={faPlus} />
      New project
    </wa-button>
  );

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.projects}
        title="Projects"
        description="Each project has its own users, keys, email provider, email design, and team."
        actions={newButton}
      />
      <BootstrapTokenWarning />

      {invitations.length > 0 && (
        <Section title="Invitations">
          <ul className="flex flex-col gap-3">
            {invitations.map((invitation) => (
              <li
                key={invitation.name}
                className="flex flex-wrap items-center justify-between gap-3"
              >
                <div className="min-w-0 text-sm">
                  <div className="font-medium">{invitation.projectDisplayName}</div>
                  <div className="text-quiet">
                    {invitation.inviterEmail
                      ? `${invitation.inviterEmail} invited you`
                      : "You were invited"}{" "}
                    as {roleLabels[invitation.role].toLowerCase()}.
                  </div>
                </div>
                <div className="flex gap-2">
                  <wa-button
                    size="s"
                    appearance="outlined"
                    disabled={decline.isPending}
                    onClick={() => decline.mutate({ name: invitation.name })}
                  >
                    Decline
                  </wa-button>
                  <wa-button
                    size="s"
                    variant={instanceAdmin ? "neutral" : "brand"}
                    loading={accept.isPending}
                    onClick={() => accept.mutate({ name: invitation.name })}
                  >
                    Accept
                  </wa-button>
                </div>
              </li>
            ))}
          </ul>
        </Section>
      )}

      <QueryView query={query}>
        {() => {
          const listed = projects ?? [];
          const offered =
            local &&
            instanceAdmin &&
            (!example.isIdle ||
              (!query.hasNextPage &&
                !listed.some((project) => project.displayName === EXAMPLE_PROJECT)));
          const exampleCard = offered && <ExampleProject example={example} />;
          if (listed.length > 0) {
            return (
              <>
                <ul className="stagger grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
                  {exampleCard}
                  {listed.map((project) => (
                    <li key={project.name}>
                      <Link
                        to={projectPath(lastSegment(project.name))}
                        className="group lift flex h-full flex-col justify-between gap-6 bg-raised p-5 line hover:border-brand"
                      >
                        <div className="min-w-0">
                          <h2 className="truncate font-semibold">{project.displayName}</h2>
                          <p className="mt-1 text-sm text-quiet">
                            {instanceAdmin ? "Created" : `${roleLabels[project.role]} · created`}{" "}
                            <Time value={project.createTime} />
                          </p>
                        </div>
                        <span className="flex items-center gap-2 text-sm font-medium text-brand-text">
                          Open
                          <FontAwesomeIcon
                            icon={faArrowRight}
                            className="size-3 transition-transform group-hover:translate-x-0.5"
                          />
                        </span>
                      </Link>
                    </li>
                  ))}
                </ul>
                <LoadMore query={query} className="mt-6" />
              </>
            );
          }
          if (instanceAdmin) {
            return (
              <>
                {exampleCard && (
                  <ul className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
                    {exampleCard}
                  </ul>
                )}
                <Section>
                  <EmptyState
                    icon={faFolderPlus}
                    title="Create your first project"
                    action={newButton}
                  >
                    {local
                      ? "A project is one application's sign-in. In local mode its emails are logged, not sent: each is kept in its email log, so you can build against it right away."
                      : "A project is one application's sign-in. Until it has an email provider its emails are kept in its email log instead of being sent, so you can build against it right away."}
                  </EmptyState>
                </Section>
              </>
            );
          }
          return (
            invitations.length === 0 && (
              <Section>
                <EmptyState icon={faEnvelopeOpen} title="You are not in a project yet">
                  On this instance an instance admin creates projects. Ask a project's admin to
                  invite this address.
                </EmptyState>
              </Section>
            )
          );
        }}
      </QueryView>

      <FormDialog
        label="New project"
        open={open}
        submitLabel="Create project"
        pending={create.isPending}
        gap="gap-4"
        onSubmit={submit}
        onClose={() => setOpen(false)}
      >
        <wa-input
          label="Project name"
          hint="Shown in your emails as the product name until you change it."
          required
          maxlength={100}
          value={name}
          onInput={(event) => setName(inputValue(event))}
        />
        <Failure error={create.error} />
      </FormDialog>
    </>
  );
}
