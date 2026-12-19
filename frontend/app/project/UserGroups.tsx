import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import { useMutation } from "@connectrpc/connect-query";
import { faPeopleGroup } from "@fortawesome/sharp-regular-svg-icons/faPeopleGroup";
import { useState } from "react";
import { Link } from "react-router";
import { lastSegment } from "~/api/names";
import { errorReason } from "~/api/transport";
import { useProject, useRefresh } from "~/dashboard/context";
import { useEveryGroup, USER_GROUP_LIMIT } from "~/data/groups";
import { ProjectGroupService } from "~/gen/emailauthn/admin/v1/group_service_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { inputValue } from "~/ui/form";
import { Failure } from "~/ui/Failure";
import { EmptyState, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { toast } from "~/ui/toast";

export function UserGroups({ user }: { user: User }) {
  const { project, canDevelop } = useProject();
  const refresh = useRefresh();
  const [choice, setChoice] = useState("");
  const groups = useEveryGroup(project.name);
  const add = useMutation(ProjectGroupService.method.addProjectGroupMembers, {
    onSuccess: async (response) => {
      await refresh();
      setChoice("");
      toast.success(
        `Added to ${response.group?.displayName}. Their tokens carry it from the next refresh.`,
      );
    },
  });
  const remove = useMutation(ProjectGroupService.method.removeProjectGroupMembers, {
    onSuccess: async (response) => {
      await refresh();
      toast.success(
        `Removed from ${response.group?.displayName}. Their tokens lose it at the next refresh.`,
      );
    },
    onError: (error) => toast.error(error),
  });
  const atCap =
    errorReason(add.error) === "LIMIT_REACHED"
      ? `This user is already in ${USER_GROUP_LIMIT} groups, the most a user can be in. Remove them from one first.`
      : undefined;

  return (
    <Section
      title="Groups"
      description="The groups whose IDs ride in this user's access tokens as the groups claim."
    >
      <QueryView query={groups}>
        {(all) => {
          const names = new Map(all.map((group) => [group.name, group.displayName]));
          const joined = user.groups;
          const open = all.filter((group) => !joined.includes(group.name));
          if (all.length === 0 && joined.length === 0) {
            return (
              <EmptyState
                icon={faPeopleGroup}
                title="This project has no groups yet"
                action={
                  <Link to="../groups" className="font-medium text-brand-text hover:underline">
                    Go to Groups
                  </Link>
                }
              >
                Create a group, then add this user to it here or there.
              </EmptyState>
            );
          }
          return (
            <div className="flex max-w-2xl flex-col gap-4">
              {joined.length === 0 ? (
                <p className="text-sm text-quiet">In no group.</p>
              ) : (
                <ul className="divide-y divide-line line" aria-label="Groups this user is in">
                  {joined.map((name) => (
                    <li
                      key={name}
                      className="flex items-center justify-between gap-3 py-1.5 pr-1.5 pl-3"
                    >
                      <Link
                        to={`../groups/${lastSegment(name)}`}
                        className="min-w-0 font-medium wrap-break-word hover:underline"
                      >
                        {names.get(name) ?? lastSegment(name)}
                      </Link>
                      {canDevelop && (
                        <wa-button
                          size="s"
                          appearance="outlined"
                          disabled={remove.isPending}
                          loading={remove.isPending && remove.variables.group === name}
                          onClick={() => remove.mutate({ group: name, users: [user.name] })}
                        >
                          <span className="sr-only">
                            Remove from {names.get(name) ?? lastSegment(name)}
                          </span>
                          <span aria-hidden="true">Remove</span>
                        </wa-button>
                      )}
                    </li>
                  ))}
                </ul>
              )}
              {canDevelop && open.length > 0 && (
                <div className="flex flex-wrap items-end gap-2">
                  <wa-select
                    className="min-w-0 flex-1 basis-64"
                    label="Add to a group"
                    placeholder="Choose a group"
                    value={choice}
                    onChange={(event) => {
                      setChoice(inputValue(event));
                      add.reset();
                    }}
                  >
                    {open.map((group) => (
                      <wa-option key={group.name} value={group.name}>
                        {group.displayName}
                      </wa-option>
                    ))}
                  </wa-select>
                  <wa-button
                    appearance="outlined"
                    disabled={choice === ""}
                    loading={add.isPending}
                    onClick={() => add.mutate({ group: choice, users: [user.name] })}
                  >
                    Add
                  </wa-button>
                </div>
              )}
              <Failure error={add.error} message={atCap} />
            </div>
          );
        }}
      </QueryView>
    </Section>
  );
}
