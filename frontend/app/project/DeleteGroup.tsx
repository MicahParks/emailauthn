import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { useMutation } from "@connectrpc/connect-query";
import { useEffect } from "react";
import { Link, useNavigate } from "react-router";
import { errorMetadata, errorReason } from "~/api/transport";
import { useRefresh } from "~/dashboard/context";
import { plural } from "~/data/format";
import { listParam } from "~/data/params";
import { ProjectGroupService } from "~/gen/emailauthn/admin/v1/group_service_pb";
import type { Group } from "~/gen/emailauthn/v1/group_pb";
import { Dialog } from "~/ui/Dialog";
import { Failure, isStale } from "~/ui/Failure";
import { toast } from "~/ui/toast";

export function DeleteGroup({
  open,
  group,
  onClose,
  onStale,
}: {
  open: boolean;
  group: Group;
  onClose: () => void;
  onStale: (error: unknown) => void;
}) {
  const navigate = useNavigate();
  const refresh = useRefresh();
  const remove = useMutation(ProjectGroupService.method.deleteProjectGroup, {
    onSuccess: async () => {
      await navigate("../groups");
      await refresh();
      toast.success(`${group.displayName} deleted.`);
    },
    onError: (error) => {
      if (!isStale(error)) return;
      onClose();
      onStale(error);
    },
  });
  const resetRemove = remove.reset;
  useEffect(() => {
    if (!open) resetRemove();
  }, [open, resetRemove]);
  const inUse = errorReason(remove.error) === "GROUP_IN_USE";
  const clients = listParam(errorMetadata(remove.error, "oidc_clients")).length;

  return (
    <Dialog label="Delete this group?" open={open} onClose={onClose}>
      <div className="flex flex-col gap-4 text-sm text-pretty">
        <p>
          <strong className="font-medium">{group.displayName}</strong> is deleted
          {group.memberCount > 0
            ? `, and its ${plural(group.memberCount, "group member")} ${group.memberCount === 1 ? "leaves" : "leave"} it`
            : ""}
          . No user is deleted. Its ID drops out of the groups claim at each user&rsquo;s next token
          refresh, so code that checks for it stops matching.
        </p>
        {inUse && (
          <wa-callout variant="danger" size="s">
            <strong className="font-medium">This group cannot be deleted yet.</strong>{" "}
            {clients > 0
              ? plural(clients, "OpenID Connect client admits", "OpenID Connect clients admit")
              : "An OpenID Connect client admits"}{" "}
            only listed groups, and this is one of them. Take it off each client&rsquo;s allowed
            groups under{" "}
            <Link to="../oidc" className="font-medium underline">
              OpenID Connect
            </Link>{" "}
            first: deleting the last listed group would let everyone in.
          </wa-callout>
        )}
        {!inUse && <Failure error={remove.error} />}
      </div>
      <wa-button slot="footer" appearance="outlined" onClick={onClose}>
        {inUse ? "Close" : "Cancel"}
      </wa-button>
      {!inUse && (
        <wa-button
          slot="footer"
          variant="danger"
          loading={remove.isPending}
          onClick={() => remove.mutate({ name: group.name, etag: group.etag })}
        >
          Delete group
        </wa-button>
      )}
    </Dialog>
  );
}
