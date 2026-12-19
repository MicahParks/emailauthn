import { useEveryProject, useInstanceAdmin } from "~/dashboard/context";
import { InstanceAdminOnly } from "~/dashboard/InstanceAdminOnly";
import { useFilters } from "~/data/params";
import type { Event } from "~/gen/emailauthn/v1/event_pb";
import { SecurityLog } from "~/security/SecurityLog";
import { PageHeader } from "~/ui/Page";
import { Segmented } from "~/ui/Segmented";
import { PAGE_DOCS } from "~/site";

const SCOPES = {
  instance: {
    parent: "instance",
    label: "Dashboard",
    description:
      "The dashboard's own events and the server's, newest first: sign-ins, accounts, access tokens, connected agents, exports, and each start with its settings and license.",
    empty:
      "Dashboard sign-ins, accounts, access tokens, agent connections, and license changes are logged here.",
  },
  projects: {
    parent: "projects/-",
    label: "Projects",
    description:
      "Every project's events in one list, newest first. An event outlives its project and whoever caused it.",
    empty: "Each project's sign-ins and changes are logged here as they happen.",
  },
};

type Scope = keyof typeof SCOPES;

export default function InstanceSecurity() {
  const admin = useInstanceAdmin();
  const projects = useEveryProject();
  const filters = useFilters();
  const scope: Scope = filters.get("scope") === "projects" ? "projects" : "instance";

  if (!admin) {
    return (
      <>
        <PageHeader docs={PAGE_DOCS.security} title="Security" />
        <InstanceAdminOnly title="Only an instance admin reads this log">
          It covers the instance and every project on it. Each project&rsquo;s own security log is
          in its sidebar, open to its members.
        </InstanceAdminOnly>
      </>
    );
  }

  const names = new Map(projects.map((project) => [project.name, project.displayName]));
  const projectLabel = (event: Event) => {
    if (event.project === "") return "";
    const name = names.get(event.project);
    if (name) return name;
    return event.target?.type === "project" && event.target.label
      ? `${event.target.label} (deleted)`
      : "A deleted project";
  };

  return (
    <SecurityLog
      key={scope}
      title="Security"
      description={SCOPES[scope].description}
      parent={SCOPES[scope].parent}
      scope={scope === "projects" ? "all-projects" : "instance"}
      projectLabel={scope === "projects" ? projectLabel : undefined}
      empty={SCOPES[scope].empty}
      lead={
        <div className="px-5 pt-4">
          <Segmented
            label="Log"
            size="s"
            value={scope}
            choices={(Object.keys(SCOPES) as Scope[]).map((key) => [key, SCOPES[key].label])}
            onChange={(chosen) =>
              filters.set({ scope: chosen === "projects" ? "projects" : "", event: "" })
            }
          />
        </div>
      }
    />
  );
}
