import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { callUnaryMethod, useTransport } from "@connectrpc/connect-query";
import { useQuery } from "@tanstack/react-query";
import { Fragment } from "react";
import { errorMessage, errorMetadata, errorReason, isNotFound } from "~/api/transport";
import { useLocalMode, useProject } from "~/dashboard/context";
import { EmailProviderService } from "~/gen/emailauthn/admin/v1/email_provider_service_pb";
import { DeliveryTracking } from "~/settings/DeliveryTracking";
import { DomainHealth } from "~/settings/DomainHealth";
import { AdminNote } from "~/settings/notes";
import { ProviderForm } from "~/settings/ProviderForm";
import { ProviderTest } from "~/settings/ProviderTest";
import { Suppressions } from "~/settings/Suppressions";
import { PageHeader } from "~/ui/Page";
import { Failed, Loading } from "~/ui/Query";
import { PAGE_DOCS } from "~/site";

function useStoredProvider(name: string) {
  const transport = useTransport();
  return useQuery({
    queryKey: ["emailProvider", name],
    structuralSharing: false,
    queryFn: async ({ signal }) => {
      try {
        const { emailProvider } = await callUnaryMethod(
          transport,
          EmailProviderService.method.getEmailProvider,
          { name },
          { signal },
        );
        return { provider: emailProvider, etag: emailProvider?.etag ?? "", unreadable: "" };
      } catch (error) {
        const unreadable = errorReason(error) === "EMAIL_PROVIDER_NOT_CONFIGURED";
        if (!unreadable && !isNotFound(error)) throw error;
        return {
          provider: undefined,
          etag: errorMetadata(error, "etag"),
          unreadable: unreadable ? errorMessage(error) : "",
        };
      }
    },
  });
}

export default function ProjectProvider() {
  const { project } = useProject();
  const local = useLocalMode() !== undefined;
  const name = `${project.name}/emailProvider`;
  const query = useStoredProvider(name);

  let body = <Loading rows={4} />;
  if (query.data) {
    const { provider, etag, unreadable } = query.data;
    const kind = provider?.config.case;
    body = (
      <>
        {unreadable && (
          <wa-callout variant="warning" className="mb-6">
            {unreadable}
          </wa-callout>
        )}
        <ProviderForm name={name} provider={provider} etag={etag}>
          {(follow) =>
            provider &&
            kind && (
              <Fragment key={kind}>
                <ProviderTest provider={provider} />
                <DeliveryTracking provider={provider} kind={kind} onMoved={follow} />
                <DomainHealth provider={provider} />
              </Fragment>
            )
          }
        </ProviderForm>
      </>
    );
  } else if (query.error) {
    body = <Failed error={query.error} retry={query.refetch} />;
  }

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.provider}
        title="Email provider"
        description={
          local
            ? "Local mode: this project's emails are logged, not sent, with or without a provider. An instance that sends email sends them through your own provider, from your own domain."
            : "Emails are sent through your own provider, from your own domain. A project with no provider captures its emails in the email log instead."
        }
      />
      <AdminNote />
      {body}
      <Suppressions project={project.name} />
    </>
  );
}
