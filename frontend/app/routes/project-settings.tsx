import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/number-input/number-input.js";
import { useMutation } from "@connectrpc/connect-query";
import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router";
import { useProject, useRefresh } from "~/dashboard/context";
import { ProjectService } from "~/gen/emailauthn/admin/v1/project_service_pb";
import { useDraft } from "~/settings/draft";
import { AdminNote } from "~/settings/notes";
import { SaveBar } from "~/settings/SaveBar";
import { Confirm } from "~/ui/Confirm";
import { isStale, useChangedElsewhere } from "~/ui/Failure";
import { DurationInput, durationUnits, unitsDuration } from "~/ui/DurationInput";
import { inputValue } from "~/ui/form";
import { PageHeader, Section } from "~/ui/Page";
import { toast } from "~/ui/toast";
import { PAGE_DOCS } from "~/site";

export default function ProjectSettings() {
  const { project, isAdmin, isOwner } = useProject();
  const refresh = useRefresh();
  const navigate = useNavigate();
  const [deleting, setDeleting] = useState(false);
  const draft = useDraft(
    {
      displayName: project.displayName,
      challengeLifetime: durationUnits(project.challengeLifetime, "minutes"),
      codeLength: String(project.codeLength),
      maxAttempts: String(project.maxAttempts),
      accessTokenLifetime: durationUnits(project.accessTokenLifetime, "minutes"),
      sessionLifetime: durationUnits(project.sessionLifetime, "days"),
      sessionIdleLifetime: durationUnits(project.sessionIdleLifetime, "days"),
    },
    project.etag,
  );
  const form = draft.value;
  const changed = useChangedElsewhere("This project");

  const update = useMutation(ProjectService.method.updateProject, {
    onMutate: () => form,
    onSuccess: async (response, request, sent) => {
      draft.follow(request.project?.etag ?? "", response.project?.etag ?? "");
      await refresh();
      draft.settle(sent);
      toast.success("Settings saved.");
    },
  });
  const remove = useMutation(ProjectService.method.deleteProject, {
    onSuccess: async () => {
      navigate("/dashboard");
      await refresh();
      toast.success(`${project.displayName} was deleted.`);
    },
    onError: (error) => {
      if (isStale(error)) setDeleting(false);
      changed.onError(error);
    },
  });

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (update.isPending) return;
    update.mutate({
      project: {
        name: project.name,
        etag: draft.etag,
        displayName: form.displayName,
        challengeLifetime: unitsDuration(form.challengeLifetime, "minutes"),
        codeLength: Number(form.codeLength),
        maxAttempts: Number(form.maxAttempts),
        accessTokenLifetime: unitsDuration(form.accessTokenLifetime, "minutes"),
        sessionLifetime: unitsDuration(form.sessionLifetime, "days"),
        sessionIdleLifetime: unitsDuration(form.sessionIdleLifetime, "days"),
      },
      updateMask: { paths: draft.paths },
    });
  };

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.settings}
        title="Settings"
        description={
          <>
            This project&rsquo;s name, and how long its codes, links, tokens, and sessions last.
            What a user signs in with is under{" "}
            <Link to="../sign-in" className="font-medium text-brand-text underline">
              Sign-in methods
            </Link>
            .
          </>
        }
      />
      <AdminNote />

      <form onSubmit={submit}>
        <Section title="Project">
          <wa-input
            className="max-w-xl"
            label="Project name"
            hint="Shown in the dashboard. The name in your emails is the product name under Email design."
            required
            maxlength={100}
            disabled={!isAdmin}
            value={form.displayName}
            onInput={(event) => draft.set({ displayName: inputValue(event) })}
          />
        </Section>

        <Section
          title="Codes and links"
          description="One email carries a code, a link, or both. Using either spends both."
        >
          <div className="flex max-w-xl flex-col gap-5">
            <DurationInput
              label="Code and link lifetime"
              hint="How long a code or link works after it is sent. 1 to 60 minutes."
              unit="minutes"
              min={1}
              max={60}
              disabled={!isAdmin}
              value={form.challengeLifetime}
              onChange={(challengeLifetime) => draft.set({ challengeLifetime })}
            />
            <wa-number-input
              label="Code length"
              hint="6 to 10 digits. A longer code is harder to guess and slower to type."
              min={6}
              max={10}
              required
              disabled={!isAdmin}
              value={form.codeLength}
              onInput={(event) => draft.set({ codeLength: inputValue(event) })}
            >
              <span slot="end" className="text-sm text-quiet">
                digits
              </span>
            </wa-number-input>
            <wa-number-input
              label="Wrong codes allowed"
              hint="3 to 10. After the last wrong code the email stops working and the user asks for a new one."
              min={3}
              max={10}
              required
              disabled={!isAdmin}
              value={form.maxAttempts}
              onInput={(event) => draft.set({ maxAttempts: inputValue(event) })}
            >
              <span slot="end" className="text-sm text-quiet">
                attempts
              </span>
            </wa-number-input>
          </div>
        </Section>

        <Section
          title="Sessions"
          description="A session is one user signed in on one device. Its access token is short-lived and refreshed in the background."
        >
          <div className="flex max-w-xl flex-col gap-5">
            <DurationInput
              label="Access token lifetime"
              hint="1 to 1440 minutes. A token your backend verifies locally keeps working until it expires, even after the session is revoked, so keep this short."
              unit="minutes"
              min={1}
              max={1440}
              disabled={!isAdmin}
              value={form.accessTokenLifetime}
              onChange={(accessTokenLifetime) => draft.set({ accessTokenLifetime })}
            />
            <DurationInput
              label="Session lifetime"
              hint="The longest a user stays signed in, however often the session refreshes. Up to 400 days."
              unit="days"
              min={1}
              max={400}
              disabled={!isAdmin}
              value={form.sessionLifetime}
              onChange={(sessionLifetime) => draft.set({ sessionLifetime })}
            />
            <DurationInput
              label="Idle session lifetime"
              hint="A session not refreshed for this long ends. 0 means no idle limit."
              unit="days"
              min={0}
              max={400}
              disabled={!isAdmin}
              value={form.sessionIdleLifetime}
              onChange={(sessionIdleLifetime) => draft.set({ sessionIdleLifetime })}
            />
          </div>
        </Section>

        <SaveBar
          dirty={draft.dirty}
          pending={update.isPending}
          error={update.error}
          what="This project"
          onDiscard={() => {
            draft.reset();
            update.reset();
          }}
        />
      </form>

      {changed.notice}
      {isOwner && (
        <Section
          title="Delete project"
          description="Deletes its users, keys, and history. This cannot be undone."
        >
          <wa-button variant="danger" appearance="outlined" onClick={() => setDeleting(true)}>
            Delete project
          </wa-button>
        </Section>
      )}

      <Confirm
        open={deleting}
        title="Delete this project?"
        confirmLabel="Delete project"
        danger
        typeToConfirm={project.displayName}
        pending={remove.isPending}
        onConfirm={() => remove.mutate({ name: project.name, etag: project.etag })}
        onClose={() => setDeleting(false)}
      >
        <strong className="font-medium">{project.displayName}</strong> is deleted with every user,
        session, API key, and event in it. Applications using its keys stop working at once.
      </Confirm>
    </>
  );
}
