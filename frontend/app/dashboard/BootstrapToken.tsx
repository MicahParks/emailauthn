import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import { Link } from "react-router";
import { useInstance } from "./context";
import { EnvVar } from "./EnvVar";
import { ACCOUNT_PATH } from "./nav";

export function BootstrapTokenWarning() {
  const instance = useInstance();
  if (!instance.data?.instance?.bootstrapTokenSet) return null;
  return (
    <wa-callout variant="warning" size="s" className="mb-6">
      <FontAwesomeIcon slot="icon" icon={faTriangleExclamation} />
      <strong className="font-medium">This instance still accepts its bootstrap token.</strong>{" "}
      Whoever holds it acts as an instance admin through the management API, with no account and no
      expiry. Once the instance is set up, unset <EnvVar>EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256</EnvVar>{" "}
      and restart the server, and give your tools an{" "}
      <Link to={ACCOUNT_PATH} className="font-medium underline">
        access token
      </Link>{" "}
      instead.
    </wa-callout>
  );
}
