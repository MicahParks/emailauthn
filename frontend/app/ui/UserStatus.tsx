import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import type { User } from "~/gen/emailauthn/v1/user_pb";

export function UserStatus({ user }: { user: User | undefined }) {
  const verified = user?.emailVerifyTime !== undefined;
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5">
      <wa-badge variant={verified ? "success" : "neutral"} appearance="filled">
        {verified ? "Verified" : "Unverified"}
      </wa-badge>
      {user?.blocked && (
        <wa-badge variant="danger" appearance="filled">
          Blocked
        </wa-badge>
      )}
    </span>
  );
}
