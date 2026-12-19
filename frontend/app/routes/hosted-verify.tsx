import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { faBan } from "@fortawesome/sharp-regular-svg-icons/faBan";
import { faBrowser } from "@fortawesome/sharp-regular-svg-icons/faBrowser";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { faClock } from "@fortawesome/sharp-regular-svg-icons/faClock";
import { faLinkSlash } from "@fortawesome/sharp-regular-svg-icons/faLinkSlash";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import type { EmailauthnError } from "@micahparks/emailauthn-web/core";
import { useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import { lastSegment } from "~/api/names";
import type { VerifyLoginLinkResponse } from "~/gen/emailauthn/hosted/v1/login_service_pb";
import { approvalBackend, landLink } from "~/hosted/backend";
import { HostedFrame, HostedNotice, HostedWorking } from "~/hosted/Frame";
import { sentences, useHostedText, type HostedStrings } from "~/hosted/strings";
import { SignIn } from "~/signin/SignIn";

type Notice = { icon: IconDefinition; title: string; text: string };

function notices(t: HostedStrings) {
  const expired: Notice = {
    icon: faClock,
    title: t.linkExpiredTitle,
    text: sentences(t, t.linkExpiredText, t.startOver),
  };
  const used: Notice = {
    icon: faCircleCheck,
    title: t.linkUsedTitle,
    text: sentences(t, t.linkUsedText, t.usedStartOver),
  };
  const invalid: Notice = {
    icon: faLinkSlash,
    title: t.linkInvalidTitle,
    text: sentences(t, t.linkInvalidText, t.startOver),
  };
  const failures: Record<string, Notice> = {
    LINK_TOKEN_INVALID: invalid,
    CHALLENGE_EXPIRED: expired,
    FLOW_EXPIRED: expired,
    CHALLENGE_ALREADY_VERIFIED: used,
    FLOW_COMPLETED: used,
  };
  return {
    invalid,
    used,
    failed: (reason: string): Notice =>
      failures[reason] ?? {
        icon: faTriangleExclamation,
        title: t.linkFailedTitle,
        text: t.linkFailedText,
      },
    elsewhere: { icon: faBrowser, title: t.approvalHereTitle, text: t.elsewhereText },
    refused: { icon: faBan, title: t.deniedTitle, text: sentences(t, t.deniedText, t.closeTab) },
  };
}

export function meta() {
  return [{ name: "robots", content: "noindex" }];
}

export function clientLoader() {
  return null;
}

export { HostedLoading as HydrateFallback } from "~/hosted/Frame";

export default function HostedVerify() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const [token] = useState(() => params.get("token") ?? "");
  const backend = useMemo(() => approvalBackend(token), [token]);
  const [landed, setLanded] = useState<VerifyLoginLinkResponse>();
  const [error, setError] = useState<EmailauthnError>();
  const [denied, setDenied] = useState(false);
  const text = useHostedText(landed?.locale);
  const t = text.strings;
  const known = useMemo(() => notices(t), [t]);

  useEffect(() => {
    if (token === "") return;
    let current = true;
    landLink(token).then(
      (response) => {
        if (!current) return;
        if (response.login) {
          void navigate(`/auth/login?login=${lastSegment(response.login.name)}`, { replace: true });
        } else {
          setLanded(response);
        }
      },
      (failure: EmailauthnError) => {
        if (current) setError(failure);
      },
    );
    return () => {
      current = false;
    };
  }, [token, navigate]);

  const notice =
    token === ""
      ? known.invalid
      : error
        ? known.failed(error.reason)
        : denied
          ? known.refused
          : landed && !landed.approval
            ? known.used
            : landed?.approval && !landed.approval.approvable
              ? known.elsewhere
              : undefined;
  let body;
  if (notice) {
    body = (
      <HostedNotice icon={notice.icon} title={notice.title}>
        {notice.text}
      </HostedNotice>
    );
  } else if (landed?.approval) {
    body = (
      <SignIn
        backend={backend}
        locale={text.locale}
        onStep={(step, element) => {
          const data = element.flow?.getState().data as { decision?: string } | undefined;
          if (step === "decided" && data?.decision === "deny") setDenied(true);
        }}
      />
    );
  } else {
    body = <HostedWorking>{t.landingWorking}</HostedWorking>;
  }

  return (
    <HostedFrame text={text} config={landed?.projectConfig}>
      {body}
    </HostedFrame>
  );
}
