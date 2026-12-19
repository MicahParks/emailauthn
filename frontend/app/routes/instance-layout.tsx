import { Outlet } from "react-router";
import { useInstanceAdmin } from "~/dashboard/context";
import { instanceNav } from "~/dashboard/nav";
import { Shell } from "~/dashboard/Shell";

export default function InstanceLayout() {
  return (
    <Shell groups={instanceNav(useInstanceAdmin())}>
      <Outlet />
    </Shell>
  );
}
