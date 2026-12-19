import { timestampMs } from "@bufbuild/protobuf/wkt";
import { useInfiniteQuery, useMutation, useQuery } from "@connectrpc/connect-query";
import { notifyManager, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { useOutletContext } from "react-router";
import { byPageToken } from "~/data/paging";
import { MemberRole } from "~/gen/emailauthn/admin/v1/member_pb";
import type { Project } from "~/gen/emailauthn/admin/v1/project_pb";
import { ProjectService } from "~/gen/emailauthn/admin/v1/project_service_pb";
import { AccountService } from "~/gen/emailauthn/dashboard/v1/account_service_pb";
import {
  LicenseState,
  type LicenseStatus,
  type LocalMode,
} from "~/gen/emailauthn/dashboard/v1/instance_pb";
import { InstanceService } from "~/gen/emailauthn/dashboard/v1/instance_service_pb";
import { SignInService } from "~/gen/emailauthn/dashboard/v1/sign_in_service_pb";

const MAX_TIMEOUT = 2 ** 31 - 1;
const PROJECT_PAGE_SIZE = 200;

export function useInstance() {
  return useQuery(InstanceService.method.getInstance, {}, { staleTime: 60_000 });
}

export function useLicense(): LicenseStatus | undefined {
  const instance = useInstance();
  const license = instance.data?.instance?.license;
  const { refetch } = instance;
  const trialEnd =
    license?.state === LicenseState.FREE_TRIAL && license.trialEndTime
      ? timestampMs(license.trialEndTime)
      : undefined;
  useEffect(() => {
    const wait = trialEnd === undefined ? undefined : trialEnd - Date.now();
    if (wait === undefined || wait > MAX_TIMEOUT) return;
    const timer = setTimeout(() => void refetch(), Math.max(wait, 0));
    return () => clearTimeout(timer);
  }, [trialEnd, refetch]);
  return license;
}

export function useLocalMode(): LocalMode | undefined {
  return useInstance().data?.instance?.localMode;
}

export type EmailFate = "logged" | "captured" | "sent";

export function useEmailFate(project: Project): EmailFate {
  const local = useLocalMode();
  if (local) return "logged";
  return project.capturesEmail ? "captured" : "sent";
}

export function useInstanceUrls() {
  const apiUri = useInstance().data?.instance?.apiUri ?? "";
  return { apiUri, mcpUri: apiUri.replace(/\/api$/, "/mcp") };
}

export function useMcp() {
  const enabled = useInstance().data?.instance?.mcp?.enabled ?? false;
  return { enabled, admin: useInstanceAdmin() };
}

export function useAccount() {
  return useQuery(AccountService.method.getAccount, {}, { retry: false });
}

export function useInstanceAdmin(): boolean {
  return useAccount().data?.account?.instanceAdmin ?? false;
}

export function useProjects() {
  const query = useInfiniteQuery(
    ProjectService.method.listProjects,
    { pageSize: PROJECT_PAGE_SIZE, pageToken: "" },
    byPageToken,
  );
  return { query, projects: query.data?.pages.flatMap((page) => page.projects) };
}

export function useEveryProject(): Project[] {
  const { query, projects } = useProjects();
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = query;
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage]);
  return projects ?? [];
}

export const roleLabels: Record<MemberRole, string> = {
  [MemberRole.UNSPECIFIED]: "",
  [MemberRole.OWNER]: "Owner",
  [MemberRole.ADMIN]: "Admin",
  [MemberRole.DEVELOPER]: "Developer",
  [MemberRole.VIEWER]: "Viewer",
};

export type ProjectContext = {
  project: Project;
  canDevelop: boolean;
  isAdmin: boolean;
  isOwner: boolean;
};

export function projectContext(project: Project): ProjectContext {
  const isOwner = project.role === MemberRole.OWNER;
  const isAdmin = isOwner || project.role === MemberRole.ADMIN;
  return {
    project,
    canDevelop: isAdmin || project.role === MemberRole.DEVELOPER,
    isAdmin,
    isOwner,
  };
}

export function useProject(): ProjectContext {
  return useOutletContext<ProjectContext>();
}

export function useRefresh() {
  const client = useQueryClient();
  return async () => {
    await client.invalidateQueries();
    await new Promise<void>((resolve) => notifyManager.schedule(resolve));
  };
}

export function useSignOut(next = "") {
  const client = useQueryClient();
  return useMutation(SignInService.method.signOut, {
    onSuccess: () => {
      client.clear();
      window.location.assign(next ? `/login?next=${encodeURIComponent(next)}` : "/login");
    },
  });
}
