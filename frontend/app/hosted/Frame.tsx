import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/card/card.js";
import "@awesome.me/webawesome-pro/dist/components/spinner/spinner.js";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { format } from "@micahparks/emailauthn-web/core";
import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import type { ProjectConfig } from "~/gen/emailauthn/v1/project_config_pb";
import { brandStyle, type Departure } from "./flow";
import { useHostedText, type HostedStrings, type HostedText } from "./strings";

function Brand({ config }: { config: ProjectConfig }) {
  const [broken, setBroken] = useState(false);
  if (config.logoUri === "" || broken) {
    if (config.productName === "") return null;
    return <p className="mb-8 text-xl font-semibold">{config.productName}</p>;
  }
  const hasDark = config.logoDarkUri !== "" && config.logoDarkUri !== config.logoUri;
  const image = "max-h-12 max-w-48 object-contain";
  return (
    <div className="mb-8">
      <img
        src={config.logoUri}
        alt={config.productName}
        referrerPolicy="no-referrer"
        className={`${image} ${hasDark ? "dark:hidden" : ""}`}
        onError={() => setBroken(true)}
      />
      {hasDark && (
        <img
          src={config.logoDarkUri}
          alt={config.productName}
          referrerPolicy="no-referrer"
          className={`${image} hidden dark:block`}
          onError={() => setBroken(true)}
        />
      )}
    </div>
  );
}

const NEUTRAL_ICON = "/sign-in.svg";

export function HostedFrame({
  text,
  config,
  title,
  note,
  children,
}: {
  text: HostedText;
  config?: ProjectConfig | undefined;
  title?: string;
  note?: ReactNode;
  children: ReactNode;
}) {
  const { locale, strings } = text;
  useEffect(() => {
    const root = document.documentElement;
    const before = root.lang;
    root.lang = locale;
    return () => {
      root.lang = before;
    };
  }, [locale]);
  const product = config?.productName ?? "";
  const icon = config?.iconUri ?? "";
  const logo = config?.logoUri ?? "";
  const darkLogo = config?.logoDarkUri || logo;
  return (
    <main
      className="flex min-h-dvh flex-col items-center justify-center bg-lowered px-4 py-10"
      style={brandStyle(config?.brandColor, config?.brandTextColor)}
    >
      <title>
        {title ?? (product === "" ? strings.title : format(strings.titleProduct, { product }))}
      </title>
      {icon !== "" ? (
        <link rel="icon" href={icon} type="image/png" />
      ) : logo === "" ? (
        <link rel="icon" href={NEUTRAL_ICON} type="image/svg+xml" />
      ) : darkLogo === logo ? (
        <link rel="icon" href={logo} />
      ) : (
        <>
          <link rel="icon" href={logo} media="(prefers-color-scheme: light)" />
          <link rel="icon" href={darkLogo} media="(prefers-color-scheme: dark)" />
        </>
      )}
      {config && <Brand config={config} />}
      <wa-card className="w-full max-w-sm">{children}</wa-card>
      {note && <p className="mt-4 max-w-sm text-center text-sm text-pretty text-quiet">{note}</p>}
    </main>
  );
}

export function HostedLoading() {
  const text = useHostedText();
  return (
    <HostedFrame text={text}>
      <HostedWorking>{text.strings.loading}</HostedWorking>
    </HostedFrame>
  );
}

export function Filled({ text, values }: { text: string; values: Record<string, ReactNode> }) {
  return text
    .split(/\{(\w+)\}/)
    .map((part, index) =>
      index % 2 === 1 ? <Fragment key={part}>{values[part]}</Fragment> : part,
    );
}

function HostedHeading({ children }: { children: ReactNode }) {
  return <h1 className="text-xl font-semibold text-balance">{children}</h1>;
}

export function HostedNotice({
  icon,
  title,
  children,
}: {
  icon: IconDefinition;
  title: string;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col items-start gap-3">
      <FontAwesomeIcon icon={icon} className="size-6 text-quiet" />
      <HostedHeading>{title}</HostedHeading>
      <p className="text-sm text-pretty text-quiet">{children}</p>
    </div>
  );
}

export function HostedAsk({
  icon,
  title,
  failed,
  actions,
  children,
}: {
  icon: IconDefinition;
  title: ReactNode;
  failed?: string | undefined;
  actions: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col items-start gap-4">
      <FontAwesomeIcon icon={icon} className="size-6 text-quiet" />
      <HostedHeading>{title}</HostedHeading>
      <p className="text-sm text-pretty text-quiet">{children}</p>
      {failed && (
        <wa-callout variant="danger" size="s" role="alert">
          {failed}
        </wa-callout>
      )}
      <div className="flex w-full flex-wrap gap-3">{actions}</div>
    </div>
  );
}

export function HostedLoadFailed({
  strings,
  onRetry,
}: {
  strings: HostedStrings;
  onRetry: () => void;
}) {
  return (
    <div className="flex flex-col items-start gap-4">
      <wa-callout variant="danger" size="s" role="alert">
        {strings.loadFailed}
      </wa-callout>
      <wa-button appearance="outlined" onClick={onRetry}>
        {strings.tryAgain}
      </wa-button>
    </div>
  );
}

export function HostedWorking({ children }: { children: ReactNode }) {
  return (
    <div className="flex items-center gap-3" role="status">
      <wa-spinner />
      <span>{children}</span>
    </div>
  );
}

export function HostedDeparture({
  strings,
  client,
  departure,
}: {
  strings: HostedStrings;
  client: string;
  departure: Departure;
}) {
  const left = useRef(false);
  const form = useRef<HTMLFormElement | null>(null);
  useEffect(() => {
    if (left.current) return;
    left.current = true;
    if (departure.kind === "redirect") window.location.assign(departure.uri);
    else if (departure.kind === "post") form.current?.submit();
  }, [departure]);

  if (departure.kind === "none") {
    return (
      <HostedNotice icon={faCircleCheck} title={strings.doneTitle}>
        {strings.closeTab}
      </HostedNotice>
    );
  }
  if (departure.kind === "refused") {
    return (
      <HostedNotice icon={faTriangleExclamation} title={strings.refusedTitle}>
        {format(strings.refusedText, { client })}
      </HostedNotice>
    );
  }
  const onward = format(strings.continueTo, { client });
  return (
    <div className="flex flex-col items-start gap-4">
      <HostedWorking>{format(strings.leaving, { client })}</HostedWorking>
      {departure.kind === "redirect" ? (
        <p className="text-sm text-quiet">
          {strings.stalled}{" "}
          <a href={departure.uri} className="font-medium text-body underline">
            {onward}
          </a>
        </p>
      ) : (
        <form ref={form} method="post" action={departure.action} className="contents">
          {departure.fields.map((field) => (
            <input key={field.name} type="hidden" name={field.name} value={field.value} />
          ))}
          <p className="text-sm text-quiet">{strings.stalled}</p>
          <wa-button type="submit" appearance="outlined" size="s">
            {onward}
          </wa-button>
        </form>
      )}
    </div>
  );
}
