import "@awesome.me/webawesome-pro/dist/components/button/button.js";

export const byPageToken = {
  pageParamKey: "pageToken",
  getNextPageParam: (page: { nextPageToken: string }) => page.nextPageToken || undefined,
} as const;

export function LoadMore({
  query,
  className = "px-5 py-3 line-t",
}: {
  query: { hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => unknown };
  className?: string;
}) {
  if (!query.hasNextPage) return null;
  return (
    <div className={`flex justify-center ${className}`}>
      <wa-button
        size="s"
        appearance="outlined"
        loading={query.isFetchingNextPage}
        onClick={() => query.fetchNextPage()}
      >
        Load more
      </wa-button>
    </div>
  );
}
