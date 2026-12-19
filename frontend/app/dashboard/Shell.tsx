import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/drawer/drawer.js";
import "@awesome.me/webawesome-pro/dist/components/dropdown/dropdown.js";
import "@awesome.me/webawesome-pro/dist/components/dropdown-item/dropdown-item.js";
import { faBars } from "@fortawesome/sharp-regular-svg-icons/faBars";
import { faBookOpen } from "@fortawesome/sharp-regular-svg-icons/faBookOpen";
import { faBug } from "@fortawesome/sharp-regular-svg-icons/faBug";
import { faCircleUser } from "@fortawesome/sharp-regular-svg-icons/faCircleUser";
import { faLightbulb } from "@fortawesome/sharp-regular-svg-icons/faLightbulb";
import { faFolders } from "@fortawesome/sharp-regular-svg-icons/faFolders";
import { faRightFromBracket } from "@fortawesome/sharp-regular-svg-icons/faRightFromBracket";
import { faServer } from "@fortawesome/sharp-regular-svg-icons/faServer";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useEffect, useState, type ReactNode } from "react";
import { Link, NavLink, useLocation, useNavigate } from "react-router";
import { lastSegment } from "~/api/names";
import type { Project } from "~/gen/emailauthn/admin/v1/project_pb";
import { DOCS_PATH, SUPPORT_URL } from "~/site";
import { dropdownValue } from "~/ui/dropdown";
import { Logo } from "~/ui/Logo";
import { SchemeToggle } from "~/ui/SchemeToggle";
import { useAccount, useInstanceAdmin, useSignOut } from "./context";
import { LicenseBadge } from "./License";
import { LocalModeBanner } from "./LocalMode";
import { RouteProgress } from "./RouteProgress";
import {
  ACCOUNT_PATH,
  DASHBOARD_PATH,
  INSTANCE_PATH,
  projectEmailsPath,
  projectPath,
  SYSTEM_EMAIL_PATH,
  type NavGroup,
} from "./nav";

function NavList({ groups, onNavigate }: { groups: NavGroup[]; onNavigate?: () => void }) {
  return (
    <nav className="flex flex-col gap-6" aria-label="Sections">
      {groups.map((group) => (
        <div key={group.heading}>
          <h2 className="mb-1.5 px-3 text-xs font-medium tracking-wide text-quiet uppercase">
            {group.heading}
          </h2>
          <ul className="flex flex-col gap-0.5">
            {group.items.map((item) => (
              <li key={item.to}>
                <NavLink
                  to={item.to}
                  end={item.end}
                  onClick={onNavigate}
                  className={({ isActive }) =>
                    `flex items-center gap-3 px-3 py-2 text-sm font-medium transition-colors ${
                      isActive ? "bg-brand-quiet text-brand-text" : "text-body hover:bg-lowered"
                    }`
                  }
                >
                  <FontAwesomeIcon icon={item.icon} className="size-4 shrink-0" fixedWidth />
                  {item.label}
                </NavLink>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  );
}

type ProjectLink = Pick<Project, "name" | "displayName">;

function ProjectSwitcher({ project, projects }: { project: ProjectLink; projects: ProjectLink[] }) {
  const navigate = useNavigate();
  return (
    <wa-dropdown
      className="block"
      onwa-select={(event: Event) => {
        const value = dropdownValue(event);
        navigate(value === "all" ? DASHBOARD_PATH : projectPath(value));
      }}
    >
      <wa-button slot="trigger" appearance="outlined" with-caret className="w-full" data-switcher>
        {project.displayName}
      </wa-button>
      {projects.map((other) => (
        <wa-dropdown-item key={other.name} value={lastSegment(other.name)}>
          {other.displayName}
        </wa-dropdown-item>
      ))}
      <wa-dropdown-item value="all">
        <FontAwesomeIcon slot="icon" icon={faFolders} />
        All projects
      </wa-dropdown-item>
    </wa-dropdown>
  );
}

function AccountMenu({ email, instanceAdmin }: { email: string; instanceAdmin: boolean }) {
  const navigate = useNavigate();
  const signOut = useSignOut();
  return (
    <wa-dropdown
      placement="top-start"
      className="block"
      onwa-select={(event: Event) => {
        const value = dropdownValue(event);
        if (value === "signout") {
          signOut.mutate({});
        } else if (value === "docs") {
          window.open(DOCS_PATH, "_blank", "noopener");
        } else if (value === "bug" || value === "feature") {
          window.open(`${SUPPORT_URL}?type=${value}`, "_blank", "noopener");
        } else {
          navigate(value);
        }
      }}
    >
      <wa-button slot="trigger" appearance="plain" className="w-full" data-switcher>
        <FontAwesomeIcon slot="start" icon={faCircleUser} />
        {email}
      </wa-button>
      <wa-dropdown-item value={ACCOUNT_PATH}>
        <FontAwesomeIcon slot="icon" icon={faCircleUser} />
        Account
      </wa-dropdown-item>
      {instanceAdmin && (
        <wa-dropdown-item value={INSTANCE_PATH}>
          <FontAwesomeIcon slot="icon" icon={faServer} />
          Instance
        </wa-dropdown-item>
      )}
      <wa-dropdown-item value="docs">
        <FontAwesomeIcon slot="icon" icon={faBookOpen} />
        Documentation
      </wa-dropdown-item>
      <wa-dropdown-item value="bug">
        <FontAwesomeIcon slot="icon" icon={faBug} />
        Report a bug
      </wa-dropdown-item>
      <wa-dropdown-item value="feature">
        <FontAwesomeIcon slot="icon" icon={faLightbulb} />
        Request a feature
      </wa-dropdown-item>
      <wa-dropdown-item value="signout">
        <FontAwesomeIcon slot="icon" icon={faRightFromBracket} />
        Sign out
      </wa-dropdown-item>
    </wa-dropdown>
  );
}

export function Shell({
  groups,
  project,
  projects,
  children,
}: {
  groups: NavGroup[];
  project?: ProjectLink;
  projects?: ProjectLink[];
  children: ReactNode;
}) {
  const account = useAccount();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const location = useLocation();
  useEffect(() => setDrawerOpen(false), [location.pathname]);
  const instanceAdmin = useInstanceAdmin();
  let emailLog;
  if (project) emailLog = { to: projectEmailsPath(lastSegment(project.name)), label: "Email log" };
  else if (instanceAdmin) emailLog = { to: SYSTEM_EMAIL_PATH, label: "System email" };

  const sidebar = (
    <div className="flex h-full flex-col gap-5">
      {project && <ProjectSwitcher project={project} projects={projects ?? [project]} />}
      <div className="min-h-0 flex-1 overflow-y-auto">
        <NavList groups={groups} onNavigate={() => setDrawerOpen(false)} />
      </div>
      <AccountMenu email={account.data?.account?.email ?? ""} instanceAdmin={instanceAdmin} />
    </div>
  );

  return (
    <div className="min-h-dvh bg-lowered lg:grid lg:grid-cols-[16.5rem_1fr]">
      <aside className="sticky top-0 hidden h-dvh flex-col gap-5 bg-raised p-4 line-r lg:flex">
        <Link to={DASHBOARD_PATH} className="px-2 py-1 text-lg">
          <Logo />
        </Link>
        {sidebar}
      </aside>

      <wa-drawer
        label="Menu"
        placement="start"
        open={drawerOpen}
        light-dismiss
        onwa-hide={(event: Event) => {
          if (event.target === event.currentTarget) setDrawerOpen(false);
        }}
      >
        {sidebar}
      </wa-drawer>

      <div className="flex min-w-0 flex-col">
        <RouteProgress />
        <LocalModeBanner log={emailLog} />
        <div className="flex items-center gap-3 bg-raised px-4 py-2 line-b max-lg:not-has-[wa-button]:hidden sm:px-6">
          <LicenseBadge />
          <SchemeToggle className="ml-auto max-lg:hidden" />
        </div>
        <header className="sticky top-0 z-10 flex items-center gap-x-3 bg-raised px-4 py-2.5 line-b sm:px-6 lg:hidden">
          <wa-button
            appearance="plain"
            size="s"
            className="-ml-2"
            onClick={() => setDrawerOpen(true)}
          >
            <FontAwesomeIcon icon={faBars} />
            <span className="sr-only">Open menu</span>
          </wa-button>
          <Link to={DASHBOARD_PATH} className="text-base" aria-label="EmailAuthn">
            <Logo />
          </Link>
          {project && (
            <span className="min-w-0 flex-1 truncate text-right text-sm font-medium">
              {project.displayName}
            </span>
          )}
          <SchemeToggle className="ml-auto" />
        </header>
        <main
          key={location.pathname}
          className="enter mx-auto w-full max-w-6xl min-w-0 flex-1 px-4 py-6 sm:px-6 lg:py-8"
        >
          {children}
        </main>
      </div>
    </div>
  );
}
