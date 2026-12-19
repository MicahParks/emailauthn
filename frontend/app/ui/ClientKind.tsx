import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import { OidcClientKind } from "~/gen/emailauthn/admin/v1/oidc_client_pb";

export function ClientKind({ kind }: { kind: OidcClientKind }) {
  const open = kind === OidcClientKind.PUBLIC;
  return (
    <wa-badge variant={open ? "brand" : "neutral"} appearance="filled">
      {open ? "Public" : "Confidential"}
    </wa-badge>
  );
}
