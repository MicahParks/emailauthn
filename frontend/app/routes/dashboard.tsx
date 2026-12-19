import { useEffect } from "react";
import { Outlet, useLocation, useNavigate } from "react-router";
import { isUnauthenticated } from "~/api/transport";
import { useAccount } from "~/dashboard/context";
import { Failed } from "~/ui/Query";

export default function Dashboard() {
  const account = useAccount();
  const navigate = useNavigate();
  const location = useLocation();
  const signedOut = isUnauthenticated(account.error);
  useEffect(() => {
    if (signedOut) {
      navigate(`/login?next=${encodeURIComponent(location.pathname + location.search)}`, {
        replace: true,
      });
    }
  }, [signedOut, navigate, location.pathname, location.search]);
  if (account.data) return <Outlet />;
  if (account.isPending || signedOut) return <div className="min-h-dvh bg-lowered" />;
  return (
    <main className="mx-auto max-w-lg p-6">
      <Failed error={account.error} retry={account.refetch} />
    </main>
  );
}
