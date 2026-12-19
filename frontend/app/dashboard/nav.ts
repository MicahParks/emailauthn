import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { faAddressCard } from "@fortawesome/sharp-regular-svg-icons/faAddressCard";
import { faChartLine } from "@fortawesome/sharp-regular-svg-icons/faChartLine";
import { faEnvelope } from "@fortawesome/sharp-regular-svg-icons/faEnvelope";
import { faEnvelopes } from "@fortawesome/sharp-regular-svg-icons/faEnvelopes";
import { faFolders } from "@fortawesome/sharp-regular-svg-icons/faFolders";
import { faKey } from "@fortawesome/sharp-regular-svg-icons/faKey";
import { faListTimeline } from "@fortawesome/sharp-regular-svg-icons/faListTimeline";
import { faFingerprint } from "@fortawesome/sharp-regular-svg-icons/faFingerprint";
import { faGear } from "@fortawesome/sharp-regular-svg-icons/faGear";
import { faPeopleGroup } from "@fortawesome/sharp-regular-svg-icons/faPeopleGroup";
import { faPalette } from "@fortawesome/sharp-regular-svg-icons/faPalette";
import { faPaperPlane } from "@fortawesome/sharp-regular-svg-icons/faPaperPlane";
import { faShareNodes } from "@fortawesome/sharp-regular-svg-icons/faShareNodes";
import { faShieldHalved } from "@fortawesome/sharp-regular-svg-icons/faShieldHalved";
import { faSignature } from "@fortawesome/sharp-regular-svg-icons/faSignature";
import { faUsers } from "@fortawesome/sharp-regular-svg-icons/faUsers";
import { faUserGroup } from "@fortawesome/sharp-regular-svg-icons/faUserGroup";
import { faWebhook } from "@fortawesome/sharp-regular-svg-icons/faWebhook";

type NavItem = {
  label: string;
  to: string;
  icon: IconDefinition;
  end?: boolean;
};

export type NavGroup = {
  heading: string;
  items: NavItem[];
};

export const DASHBOARD_PATH = "/dashboard";
export const projectPath = (project: string) => `${DASHBOARD_PATH}/projects/${project}`;
export const projectEmailsPath = (project: string) => `${projectPath(project)}/emails`;
const SECURITY_PATH = `${DASHBOARD_PATH}/security`;
export const SYSTEM_EMAIL_PATH = `${DASHBOARD_PATH}/system-email`;
export const ACCOUNT_PATH = `${DASHBOARD_PATH}/account`;
export const INSTANCE_PATH = `${DASHBOARD_PATH}/instance`;

export function instanceNav(instanceAdmin: boolean): NavGroup[] {
  const items: NavItem[] = [{ label: "Projects", to: DASHBOARD_PATH, icon: faFolders, end: true }];
  if (instanceAdmin) {
    items.push(
      { label: "Security", to: SECURITY_PATH, icon: faListTimeline },
      { label: "System email", to: SYSTEM_EMAIL_PATH, icon: faEnvelopes },
    );
  }
  return [{ heading: "Instance", items }];
}

export function projectNav(project: string): NavGroup[] {
  const base = projectPath(project);
  return [
    {
      heading: "Data",
      items: [
        { label: "Overview", to: base, icon: faChartLine, end: true },
        { label: "Users", to: `${base}/users`, icon: faUsers },
        { label: "Groups", to: `${base}/groups`, icon: faPeopleGroup },
        { label: "Security", to: `${base}/security`, icon: faListTimeline },
        { label: "Email log", to: projectEmailsPath(project), icon: faEnvelope },
      ],
    },
    {
      heading: "Integrate",
      items: [
        { label: "API keys", to: `${base}/keys`, icon: faKey },
        { label: "Webhooks", to: `${base}/webhooks`, icon: faWebhook },
        { label: "OpenID Connect", to: `${base}/oidc`, icon: faAddressCard },
        { label: "Signing keys", to: `${base}/signing-keys`, icon: faSignature },
      ],
    },
    {
      heading: "Project",
      items: [
        { label: "Sign-in methods", to: `${base}/sign-in`, icon: faFingerprint },
        { label: "Social providers", to: `${base}/social-providers`, icon: faShareNodes },
        { label: "Email provider", to: `${base}/provider`, icon: faPaperPlane },
        { label: "Email design", to: `${base}/design`, icon: faPalette },
        { label: "Abuse rules", to: `${base}/abuse`, icon: faShieldHalved },
        { label: "Settings", to: `${base}/settings`, icon: faGear },
        { label: "Team", to: `${base}/team`, icon: faUserGroup },
      ],
    },
  ];
}
