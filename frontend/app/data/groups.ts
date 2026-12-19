import { useInfiniteQuery } from "@connectrpc/connect-query";
import { useEffect } from "react";
import { ProjectGroupService } from "~/gen/emailauthn/admin/v1/group_service_pb";
import { GroupAutoJoin, type Group } from "~/gen/emailauthn/v1/group_pb";
import type { QueryState } from "~/ui/Query";
import { byPageToken } from "./paging";

export const GROUP_PAGE_SIZE = 50;
export const USER_GROUP_LIMIT = 25;
const MOST_PER_PAGE = 200;

export function useEveryGroup(project: string): QueryState<Group[]> {
  const query = useInfiniteQuery(
    ProjectGroupService.method.listProjectGroups,
    { parent: project, pageSize: MOST_PER_PAGE, pageToken: "" },
    byPageToken,
  );
  const { hasNextPage, isFetchingNextPage, isError, fetchNextPage } = query;
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage && !isError) void fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, isError, fetchNextPage]);
  return {
    data: hasNextPage ? undefined : query.data?.pages.flatMap((page) => page.groups),
    error: query.error,
    isPending: !isError,
    refetch: hasNextPage ? fetchNextPage : query.refetch,
  };
}

export function autoJoinText(group: Group): string | undefined {
  if (group.autoJoin === GroupAutoJoin.EVERYONE) return "Every new user";
  if (group.autoJoin === GroupAutoJoin.DOMAINS) {
    return `New users at ${group.autoJoinDomains.join(", ")}`;
  }
  return undefined;
}
