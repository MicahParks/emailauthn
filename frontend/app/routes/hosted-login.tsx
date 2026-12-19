import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { timestampMs } from "@bufbuild/protobuf/wkt";
import { faBrowser } from "@fortawesome/sharp-regular-svg-icons/faBrowser";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { faCircleUser } from "@fortawesome/sharp-regular-svg-icons/faCircleUser";
import { faClock } from "@fortawesome/sharp-regular-svg-icons/faClock";
import { faLinkSlash } from "@fortawesome/sharp-regular-svg-icons/faLinkSlash";
import { faRotateLeft } from "@fortawesome/sharp-regular-svg-icons/faRotateLeft";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import { format } from "@micahparks/emailauthn-web/core";
import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { useSearchParams } from "react-router";
import { FlowState } from "~/gen/emailauthn/v1/flow_pb";
import { completed, hostedLogin } from "~/hosted/backend";
import { departureOf } from "~/hosted/flow";
import {
  Filled,
  HostedAsk,
  HostedDeparture,
  HostedFrame,
  HostedLoadFailed,
  HostedLoading,
  HostedNotice,
  HostedWorking,
} from "~/hosted/Frame";
import { sentences, signedInText, useHostedText } from "~/hosted/strings";
import { SignIn } from "~/signin/SignIn";

const MAX_DELAY_MS = 2 ** 31 - 1;

export function meta() {
  return [{ name: "robots", content: "noindex" }];
}

export function clientLoader() {
  return null;
}

export { HostedLoading as HydrateFallback } from "~/hosted/Frame";

function useNow(until: number | undefined): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (until === undefined || until <= Date.now()) return;
    const timer = setTimeout(
      () => setNow(Date.now()),
      Math.min(until - Date.now() + 250, MAX_DELAY_MS),
    );
    return () => clearTimeout(timer);
  }, [until]);
  return now;
}

export default function HostedLogin() {
  const [params] = useSearchParams();
  const id = params.get("login") ?? "";
  const hosted = useMemo(() => hostedLogin(`logins/${id}`), [id]);
  const { login, error, end, completion, finishing, stuck, asking, confirming, confirmFailed } =
    useSyncExternalStore(hosted.subscribe, hosted.getState);
  const [leaving, setLeaving] = useState(false);
  const expiry = login?.expireTime ? timestampMs(login.expireTime) : undefined;
  const now = useNow(expiry);
  const text = useHostedText(login?.locale);
  const t = text.strings;

  useEffect(() => {
    if (id !== "") hosted.load();
  }, [hosted, id]);

  const denied = (login?.errorMessage ?? "") !== "";
  const done = completed(login);

  if (!login) {
    if (id === "" || ["NOT_FOUND", "INVALID_ARGUMENT"].includes(error?.code.toUpperCase() ?? "")) {
      return (
        <HostedFrame text={text}>
          <HostedNotice icon={faLinkSlash} title={t.missingTitle}>
            {sentences(t, t.missingText, t.startOver)}
          </HostedNotice>
        </HostedFrame>
      );
    }
    if (error?.reason === "FLOW_EXPIRED") {
      return (
        <HostedFrame text={text}>
          <HostedNotice icon={faClock} title={t.expiredTitle}>
            {sentences(t, t.expiredText, t.startOver)}
          </HostedNotice>
        </HostedFrame>
      );
    }
    if (error?.reason === "FLOW_TOKEN_INVALID") {
      return (
        <HostedFrame text={text}>
          <HostedNotice icon={faBrowser} title={t.unboundTitle}>
            {t.unboundText}
          </HostedNotice>
        </HostedFrame>
      );
    }
    if (error?.reason === "FLOW_COMPLETED") {
      return (
        <HostedFrame text={text}>
          <HostedNotice icon={faCircleCheck} title={t.doneTitle}>
            {t.closeTab}
          </HostedNotice>
        </HostedFrame>
      );
    }
    if (error) {
      return (
        <HostedFrame text={text}>
          <HostedLoadFailed strings={t} onRetry={() => hosted.load()} />
        </HostedFrame>
      );
    }
    return <HostedLoading />;
  }

  const client = login.clientName;
  const startOverAt = format(t.startOverAt, { client });
  const state = login.flow?.state;
  const expired =
    end === "expired" ||
    state === FlowState.EXPIRED ||
    ((!done || login?.confirmApproval) && expiry !== undefined && expiry <= now);
  const returnNote = () => {
    const origin = login.returnOrigin !== "" && (
      <Filled
        text={t.returnNote}
        values={{ origin: <span className="break-all">{login.returnOrigin}</span> }}
      />
    );
    const stepUp = login.stepUp && format(t.stepUpNote, { client });
    return stepUp && origin ? (
      <Filled text={t.sentences} values={{ first: stepUp, second: origin }} />
    ) : (
      stepUp || origin
    );
  };
  let body;
  let note;
  if (denied) {
    body = (
      <div className="flex flex-col items-start gap-4">
        <HostedNotice icon={faTriangleExclamation} title={t.accessRefusedTitle}>
          {login.errorMessage}
        </HostedNotice>
        {leaving && completion ? (
          <HostedDeparture strings={t} client={client} departure={departureOf(completion)} />
        ) : (
          end === "" && (
            <>
              {leaving && stuck && (
                <wa-callout variant="danger" size="s" role="alert">
                  {t.actionFailed}
                </wa-callout>
              )}
              <wa-button
                appearance="outlined"
                loading={leaving && !stuck}
                onClick={() => {
                  setLeaving(true);
                  if (!completion) hosted.leave();
                }}
              >
                {format(t.backTo, { client })}
              </wa-button>
            </>
          )
        )}
      </div>
    );
  } else if (completion) {
    body = <HostedDeparture strings={t} client={client} departure={departureOf(completion)} />;
  } else if (end === "taken") {
    body = (
      <HostedNotice icon={faCircleCheck} title={t.doneTitle}>
        {t.closeTab}
      </HostedNotice>
    );
  } else if (expired) {
    body = (
      <HostedNotice icon={faClock} title={t.expiredTitle}>
        {sentences(t, t.expiredText, startOverAt)}
      </HostedNotice>
    );
  } else if (end === "unbound") {
    body = (
      <HostedNotice icon={faBrowser} title={t.unboundTitle}>
        {startOverAt}
      </HostedNotice>
    );
  } else if (end === "restart") {
    body = (
      <HostedNotice icon={faRotateLeft} title={t.restartTitle}>
        {format(t.restartText, { client })}
      </HostedNotice>
    );
  } else if (end === "blocked") {
    body = (
      <HostedNotice icon={faTriangleExclamation} title={t.refusedTitle}>
        {t.errorUserBlocked}
      </HostedNotice>
    );
  } else if (end === "failed" || state === FlowState.FAILED || state === FlowState.CANCELLED) {
    body = (
      <HostedNotice icon={faTriangleExclamation} title={t.failedTitle}>
        {startOverAt}
      </HostedNotice>
    );
  } else if (asking) {
    const address = <span className="wrap-anywhere">{login.confirmAddress}</span>;
    body = (
      <HostedAsk
        icon={faCircleUser}
        title={<Filled text={t.confirmSessionAsk} values={{ client, address }} />}
        failed={confirmFailed ? t.actionFailed : undefined}
        actions={
          <>
            <wa-button
              variant="brand"
              className="flex-1"
              loading={confirming}
              onClick={() => hosted.confirm()}
            >
              {t.continue}
            </wa-button>
            <wa-button
              appearance="outlined"
              className="flex-1"
              disabled={confirming}
              onClick={() => hosted.useAnother()}
            >
              {t.useAnotherAccount}
            </wa-button>
          </>
        }
      >
        {sentences(
          t,
          signedInText(t, login.projectConfig?.productName ?? ""),
          format(t.confirmSessionText, { client }),
        )}
      </HostedAsk>
    );
    note = returnNote();
  } else if (finishing) {
    body = <HostedWorking>{t.socialReturning}</HostedWorking>;
  } else if (stuck) {
    body = <HostedLoadFailed strings={t} onRetry={() => hosted.leave()} />;
  } else {
    body = <SignIn backend={hosted.backend} email={login.loginHint} locale={text.locale} />;
    note = returnNote();
  }

  return (
    <HostedFrame
      text={text}
      config={login.projectConfig}
      title={format(t.titleProduct, { product: client })}
      note={note}
    >
      {body}
    </HostedFrame>
  );
}
