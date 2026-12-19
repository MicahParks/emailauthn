import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faArrowRightFromBracket } from "@fortawesome/sharp-regular-svg-icons/faArrowRightFromBracket";
import { faBrowser } from "@fortawesome/sharp-regular-svg-icons/faBrowser";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { faClock } from "@fortawesome/sharp-regular-svg-icons/faClock";
import { format } from "@micahparks/emailauthn-web/core";
import { useSearchParams } from "react-router";
import { errorReason, isUnanswerable } from "~/api/transport";
import { LoginService } from "~/gen/emailauthn/hosted/v1/login_service_pb";
import { departureOf } from "~/hosted/flow";
import {
  HostedAsk,
  HostedDeparture,
  HostedFrame,
  HostedLoadFailed,
  HostedLoading,
  HostedNotice,
} from "~/hosted/Frame";
import { sentences, signedInText, useHostedText } from "~/hosted/strings";

export function meta() {
  return [{ name: "robots", content: "noindex" }];
}

export function clientLoader() {
  return null;
}

export { HostedLoading as HydrateFallback } from "~/hosted/Frame";

export default function HostedLogout() {
  const [params] = useSearchParams();
  const id = params.get("logout") ?? "";
  const name = `logouts/${id}`;
  const fetched = useQuery(
    LoginService.method.getLogout,
    { name },
    { enabled: id !== "", staleTime: Infinity, retry: false, refetchOnWindowFocus: false },
  );
  const answer = useMutation(LoginService.method.confirmLogout);

  const logout = fetched.data?.logout;
  const text = useHostedText(logout?.locale);
  const t = text.strings;
  const config = logout?.projectConfig;
  const product = config?.productName ?? "";
  const title = product === "" ? t.signOut : format(t.signOutOf, { product });
  const reason = errorReason(fetched.error ?? answer.error);

  let body;
  if (id === "" || isUnanswerable(fetched.error)) {
    body = (
      <HostedNotice icon={faBrowser} title={t.logoutUnboundTitle}>
        {sentences(t, t.logoutUnboundText, t.logoutStartOver)}
      </HostedNotice>
    );
  } else if (reason === "FLOW_COMPLETED") {
    body = (
      <HostedNotice icon={faCircleCheck} title={t.logoutAnsweredTitle}>
        {t.closeTab}
      </HostedNotice>
    );
  } else if (reason === "FLOW_EXPIRED") {
    body = (
      <HostedNotice icon={faClock} title={t.logoutExpiredTitle}>
        {sentences(t, t.expiredText, t.logoutStartOver)}
      </HostedNotice>
    );
  } else if (fetched.error) {
    body = <HostedLoadFailed strings={t} onRetry={() => fetched.refetch()} />;
  } else if (!logout) {
    return <HostedLoading />;
  } else if (answer.isSuccess) {
    const departure = departureOf({
      redirectUri: answer.data.redirectUri,
      formAction: "",
      formFields: [],
    });
    body =
      departure.kind === "none" ? (
        <HostedNotice
          icon={faCircleCheck}
          title={answer.variables.confirm ? t.signedOutTitle : t.stillSignedInTitle}
        >
          {t.closeTab}
        </HostedNotice>
      ) : (
        <HostedDeparture strings={t} client={logout.clientName} departure={departure} />
      );
  } else {
    const client = logout.clientName;
    body = (
      <HostedAsk
        icon={faArrowRightFromBracket}
        title={client === "" ? t.signOutAsk : format(t.signOutOfAsk, { client })}
        failed={answer.error ? t.actionFailed : undefined}
        actions={
          <>
            <wa-button
              variant="brand"
              className="flex-1"
              loading={answer.isPending && answer.variables.confirm === true}
              disabled={answer.isPending}
              onClick={() => answer.mutate({ name, confirm: true })}
            >
              {t.signOut}
            </wa-button>
            <wa-button
              appearance="outlined"
              className="flex-1"
              loading={answer.isPending && answer.variables.confirm === false}
              disabled={answer.isPending}
              onClick={() => answer.mutate({ name, confirm: false })}
            >
              {t.staySignedIn}
            </wa-button>
          </>
        }
      >
        {sentences(
          t,
          signedInText(t, product),
          ...(client === "" ? [] : [format(t.logoutAsked, { client })]),
          t.logoutEffect,
        )}
      </HostedAsk>
    );
  }

  return (
    <HostedFrame text={text} config={config} title={title}>
      {body}
    </HostedFrame>
  );
}
