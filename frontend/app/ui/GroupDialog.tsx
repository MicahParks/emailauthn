import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import "@awesome.me/webawesome-pro/dist/components/textarea/textarea.js";
import { useState } from "react";
import { errorReason } from "~/api/transport";
import { ProjectGroupService } from "~/gen/emailauthn/admin/v1/group_service_pb";
import { GroupAutoJoin, type Group } from "~/gen/emailauthn/v1/group_pb";
import { Failure } from "./Failure";
import { FieldHint } from "./FieldHint";
import { FormDialog, useResourceSave } from "./FormDialog";
import { inputValue, lines, useSeed } from "./form";

type Fields = {
  displayName: string;
  description: string;
  autoJoin: GroupAutoJoin;
  domains: string;
};

function fieldsOf(group: Group | null): Fields {
  return {
    displayName: group?.displayName ?? "",
    description: group?.description ?? "",
    autoJoin: group?.autoJoin || GroupAutoJoin.OFF,
    domains: group?.autoJoinDomains.join("\n") ?? "",
  };
}

export function GroupDialog({
  open,
  group,
  parent,
  onClose,
  onCreated,
}: {
  open: boolean;
  group: Group | null;
  parent: string;
  onClose: () => void;
  onCreated?: (group: Group) => void;
}) {
  const [fields, setFields] = useState(() => fieldsOf(group));
  const [saved, setSaved] = useState(group);
  const set = (patch: Partial<Fields>) => setFields((current) => ({ ...current, ...patch }));

  const save = useResourceSave(
    ProjectGroupService.method.createProjectGroup,
    ProjectGroupService.method.updateProjectGroup,
    {
      saved: "Group saved.",
      onCreated: (response) => {
        if (response.group) onCreated?.(response.group);
      },
      onClose,
    },
  );
  const reseed = useSeed(open, group?.name, () => {
    setFields(fieldsOf(group));
    setSaved(group);
    save.reset();
  });

  const byDomain = fields.autoJoin === GroupAutoJoin.DOMAINS;
  const domains = byDomain ? lines(fields.domains) : [];
  const nameTaken =
    errorReason(save.failure) === "ALREADY_EXISTS"
      ? "This project already has a group with this name. Names ignore capital letters."
      : undefined;
  const domainsMissing =
    byDomain && domains.length === 0 ? "List at least one domain, such as example.com." : undefined;

  const submit = () => {
    if (domainsMissing) return;
    const message = {
      displayName: fields.displayName.trim(),
      description: fields.description.trim(),
      autoJoin: fields.autoJoin,
      autoJoinDomains: domains,
    };
    if (!saved) {
      save.create({ parent, group: message });
      return;
    }
    const before = fieldsOf(saved);
    const joining = fields.autoJoin !== before.autoJoin || fields.domains !== before.domains;
    const paths = [
      message.displayName !== before.displayName && "display_name",
      message.description !== before.description && "description",
      joining && "auto_join",
      joining && "auto_join_domains",
    ].filter((path) => path !== false);
    if (paths.length === 0) return onClose();
    save.update({
      group: { name: saved.name, etag: saved.etag, ...message },
      updateMask: { paths },
    });
  };

  return (
    <FormDialog
      label={group ? "Edit group" : "New group"}
      open={open}
      submitLabel={group ? "Save" : "Create group"}
      pending={save.pending}
      disabled={save.stale}
      onSubmit={submit}
      onClose={onClose}
    >
      <wa-input
        label="Name"
        required
        maxlength={100}
        autocomplete="off"
        value={fields.displayName}
        onInput={(event) => {
          set({ displayName: inputValue(event) });
          save.reset();
        }}
      >
        <FieldHint
          hint="Such as “Staff” or “Beta testers”. Renaming is safe: tokens carry the group's ID, not its name."
          error={nameTaken}
        />
      </wa-input>
      <wa-textarea
        label="Description"
        rows={2}
        maxlength={500}
        hint="Optional. What membership means, for whoever reads this next."
        value={fields.description}
        onInput={(event) => set({ description: inputValue(event) })}
      />
      <wa-radio-group
        label="Automatic membership"
        hint="Applied once, when a user is created. Changing it leaves existing users where they are."
        value={String(fields.autoJoin)}
        onChange={(event) => set({ autoJoin: Number(inputValue(event)) as GroupAutoJoin })}
      >
        <wa-radio value={String(GroupAutoJoin.OFF)}>Off: group members are added by hand</wa-radio>
        <wa-radio value={String(GroupAutoJoin.EVERYONE)}>Every new user joins</wa-radio>
        <wa-radio value={String(GroupAutoJoin.DOMAINS)}>
          New users at certain email domains join
        </wa-radio>
      </wa-radio-group>
      {byDomain && (
        <wa-textarea
          label="Domains"
          rows={2}
          autocomplete="off"
          spellcheck={false}
          placeholder="example.com"
          value={fields.domains}
          onInput={(event) => set({ domains: inputValue(event) })}
        >
          <FieldHint
            hint="One per line. A subdomain matches its parent, and the user's primary address decides. At most 50."
            error={domainsMissing}
          />
        </wa-textarea>
      )}
      {!nameTaken && <Failure error={save.failure} what="This group" onReloaded={reseed} />}
    </FormDialog>
  );
}
