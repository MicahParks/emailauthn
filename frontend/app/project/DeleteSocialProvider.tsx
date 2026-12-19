import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useMutation } from "@connectrpc/connect-query";
import { useEffect, useState } from "react";
import { Link } from "react-router";
import { errorMetadata, errorReason } from "~/api/transport";
import { useRefresh } from "~/dashboard/context";
import { plural } from "~/data/format";
import type { SocialProvider } from "~/gen/emailauthn/admin/v1/social_provider_pb";
import { SocialProviderService } from "~/gen/emailauthn/admin/v1/social_provider_service_pb";
import { Dialog } from "~/ui/Dialog";
import { Failure, isStale } from "~/ui/Failure";
import { inputValue } from "~/ui/form";
import { toast } from "~/ui/toast";

export const ONLY_WAY_IN = (
  <>
    It is the only way to sign in to this project. Turn on email, passwords, or passkeys under{" "}
    <Link to="../sign-in" className="font-medium underline">
      Sign-in methods
    </Link>
    , or enable another provider, first.
  </>
);

export function DeleteSocialProvider({
  provider,
  onClose,
  onStale,
}: {
  provider: SocialProvider | null;
  onClose: () => void;
  onStale: (error: unknown) => void;
}) {
  const refresh = useRefresh();
  const [typed, setTyped] = useState("");
  const remove = useMutation(SocialProviderService.method.deleteSocialProvider, {
    onSuccess: async (response) => {
      await refresh();
      onClose();
      toast.success(
        response.deletedIdentityCount > 0
          ? `Provider deleted, and ${plural(response.deletedIdentityCount, "linked account")} with it.`
          : "Provider deleted.",
      );
    },
    onError: (error) => {
      if (!isStale(error)) return;
      onClose();
      onStale(error);
    },
  });
  const resetRemove = remove.reset;
  const open = provider !== null;
  useEffect(() => {
    if (open) return;
    setTyped("");
    resetRemove();
  }, [open, resetRemove]);

  const reason = errorReason(remove.error);
  const linked = Number(errorMetadata(remove.error, "linked_identity_count")) || 0;
  const inUse = reason === "SOCIAL_IDENTITY_IN_USE" || reason === "LAST_SIGN_IN_METHOD";
  const onlyWayIn = reason === "FACTOR_NOT_ENABLED";
  const label = provider?.displayName ?? "";
  const id = provider?.id ?? "";

  return (
    <Dialog label={`Delete ${label}?`} open={open} onClose={onClose}>
      <div className="flex flex-col gap-4 text-sm text-pretty">
        <p>
          <strong className="font-medium">{label}</strong> leaves the sign-in page at once, and no
          one can sign in through it. Its client ID and secret are deleted.
        </p>
        {onlyWayIn && (
          <wa-callout variant="danger" size="s">
            <strong className="font-medium">{label} cannot be deleted yet.</strong> {ONLY_WAY_IN}
          </wa-callout>
        )}
        {inUse && (
          <>
            <wa-callout variant="warning" size="s">
              <strong className="font-medium">
                {linked > 0
                  ? `${plural(linked, "user has", "users have")} a ${label} account linked.`
                  : `Users have a ${label} account linked.`}
              </strong>{" "}
              Deleting the provider unlinks them all. Each user stays, and signs in another way: by
              email, or with a password or passkey they already set. A user with none of those is
              locked out until one of them is turned on.
            </wa-callout>
            <wa-input
              label={`Type ${id} to delete it and unlink them`}
              autocomplete="off"
              value={typed}
              onInput={(event) => setTyped(inputValue(event))}
            />
          </>
        )}
        {!inUse && !onlyWayIn && <Failure error={remove.error} />}
      </div>
      <wa-button slot="footer" appearance="outlined" onClick={onClose}>
        {onlyWayIn ? "Close" : "Cancel"}
      </wa-button>
      {!onlyWayIn && (
        <wa-button
          slot="footer"
          variant="danger"
          loading={remove.isPending}
          disabled={remove.isPending || (inUse && typed.trim() !== id)}
          onClick={() =>
            provider && remove.mutate({ name: provider.name, force: inUse, etag: provider.etag })
          }
        >
          {inUse ? "Delete and unlink" : "Delete provider"}
        </wa-button>
      )}
    </Dialog>
  );
}
