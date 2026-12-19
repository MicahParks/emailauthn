import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { faShareNodes } from "@fortawesome/sharp-regular-svg-icons/faShareNodes";
import { faTrash } from "@fortawesome/sharp-regular-svg-icons/faTrash";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState, type ReactNode } from "react";
import { latestOf } from "~/api/names";
import { errorMessage, errorReason, isDenied } from "~/api/transport";
import { useProject, useRefresh } from "~/dashboard/context";
import { useFilters } from "~/data/params";
import { providerKind } from "~/data/social";
import type { SocialProvider } from "~/gen/emailauthn/admin/v1/social_provider_pb";
import { SocialProviderService } from "~/gen/emailauthn/admin/v1/social_provider_service_pb";
import { SocialProviderTestService } from "~/gen/emailauthn/dashboard/v1/social_provider_test_service_pb";
import { DeleteSocialProvider, ONLY_WAY_IN } from "~/project/DeleteSocialProvider";
import { providerSlug, SocialProviderTestResult } from "~/project/SocialProviderTest";
import { AdminNote } from "~/settings/notes";
import { PAGE_DOCS } from "~/site";
import { CopyValue } from "~/ui/CopyValue";
import { isStale, useChangedElsewhere } from "~/ui/Failure";
import { inputChecked } from "~/ui/form";
import { EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { RowMenu } from "~/ui/RowMenu";
import { SocialProviderDialog } from "~/ui/SocialProviderDialog";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { toast } from "~/ui/toast";

export default function ProjectSocialProviders() {
  const { project, isAdmin } = useProject();
  const refresh = useRefresh();
  const filters = useFilters();
  const testName = filters.get("test");
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<SocialProvider | null>(null);
  const [deleting, setDeleting] = useState<SocialProvider | null>(null);
  const [refusal, setRefusal] = useState<ReactNode>(null);
  const changed = useChangedElsewhere("This provider");

  const providers = useQuery(SocialProviderService.method.listSocialProviders, {
    parent: project.name,
  });
  const toggle = useMutation(SocialProviderService.method.updateSocialProvider, {
    onSuccess: async (response) => {
      await refresh();
      const provider = response.socialProvider;
      toast.success(
        provider?.enabled
          ? `${provider.displayName} is on. Its button is on the sign-in page now.`
          : `${provider?.displayName} is off. Its button is gone, and linked accounts are kept.`,
      );
    },
    onError: (error, variables) => {
      if (isStale(error)) return changed.onError(error);
      const label = variables.socialProvider?.displayName;
      setRefusal(
        errorReason(error) === "FACTOR_NOT_ENABLED" ? (
          <>
            <strong className="font-medium">{label} stays on.</strong> {ONLY_WAY_IN}
          </>
        ) : (
          errorMessage(error)
        ),
      );
    },
  });
  const start = useMutation(SocialProviderTestService.method.startSocialProviderTest, {
    onSuccess: (response) => window.location.assign(response.authorizationUri),
    onError: (error, variables) => {
      const provider = providers.data?.socialProviders.find((p) => p.name === variables.name);
      setRefusal(
        <>
          <strong className="font-medium">
            The test of {provider?.displayName ?? "the provider"} could not start.
          </strong>{" "}
          {errorMessage(error)}
        </>,
      );
    },
  });
  const test = (provider: SocialProvider) => {
    setRefusal(null);
    start.mutate({ name: provider.name });
  };
  const addButton = isAdmin && (
    <wa-button variant="brand" onClick={() => setAdding(true)}>
      <FontAwesomeIcon slot="start" icon={faPlus} />
      Add provider
    </wa-button>
  );
  const tested = providers.data?.socialProviders.find(
    (provider) => provider.id === providerSlug(testName),
  );

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.social}
        title="Social providers"
        description="Let users sign in with an account they already have. Each provider is your own OAuth app, so its consent screen shows your name."
        actions={addButton}
      />
      <AdminNote />

      {testName !== "" && (
        <SocialProviderTestResult
          name={testName}
          label={tested?.displayName ?? providerSlug(testName)}
          actions={
            <>
              {tested && (
                <wa-button
                  size="s"
                  appearance="outlined"
                  loading={start.isPending}
                  onClick={() => test(tested)}
                >
                  Test again
                </wa-button>
              )}
              <wa-button size="s" appearance="outlined" onClick={() => filters.set({ test: "" })}>
                Dismiss
              </wa-button>
            </>
          }
        />
      )}

      {changed.notice}
      <Section
        title={isDenied(providers.error) ? undefined : "Providers"}
        description="Test signs you in at the provider and shows what it sent back, without linking or saving anything. Do it before you turn a provider on."
        flush
      >
        {refusal && (
          <wa-callout variant="danger" className="m-5" role="alert">
            {refusal}
          </wa-callout>
        )}
        <QueryView query={providers}>
          {(data) =>
            data.socialProviders.length === 0 ? (
              <EmptyState icon={faShareNodes} title="No social providers yet" action={addButton}>
                Add Google, Apple, GitHub, Microsoft, GitLab, Discord, or any OpenID Connect
                provider. You create the OAuth app at the provider and paste its client ID and
                secret here.
              </EmptyState>
            ) : (
              <Table label="Social providers">
                <thead>
                  <tr>
                    <Th>Provider</Th>
                    <Th>Callback URL</Th>
                    <Th>New users</Th>
                    <Th>Button</Th>
                    {isAdmin && <ThActions />}
                  </tr>
                </thead>
                <tbody>
                  {data.socialProviders.map((provider) => {
                    const pending =
                      toggle.isPending && toggle.variables.socialProvider?.name === provider.name;
                    const enabled = pending
                      ? (toggle.variables.socialProvider?.enabled ?? provider.enabled)
                      : provider.enabled;
                    return (
                      <Row key={provider.name}>
                        <Td>
                          <div className="font-medium">{provider.displayName}</div>
                          <div className="text-xs text-quiet">
                            {providerKind(provider.kind).label} ·{" "}
                            <code className="font-mono">{provider.id}</code>
                          </div>
                        </Td>
                        <Td className="max-w-96 min-w-64">
                          <CopyValue value={provider.callbackUri} label="callback URL" wrap />
                        </Td>
                        <Td className="whitespace-nowrap">
                          {provider.allowSignUp ? "May sign up" : "Existing users only"}
                        </Td>
                        <Td>
                          <wa-switch
                            size="s"
                            checked={enabled}
                            disabled={toggle.isPending || !isAdmin}
                            onChange={(event) => {
                              setRefusal(null);
                              toggle.mutate({
                                socialProvider: {
                                  name: provider.name,
                                  etag: provider.etag,
                                  displayName: provider.displayName,
                                  enabled: inputChecked(event),
                                },
                                updateMask: { paths: ["enabled"] },
                              });
                            }}
                          >
                            <span className="sr-only">{provider.displayName} </span>
                            {enabled ? "On" : "Off"}
                          </wa-switch>
                        </Td>
                        {isAdmin && (
                          <Td className="text-right whitespace-nowrap">
                            <span className="inline-flex gap-2">
                              <wa-button
                                size="s"
                                appearance="outlined"
                                loading={start.isPending && start.variables.name === provider.name}
                                disabled={start.isPending}
                                onClick={() => test(provider)}
                              >
                                Test
                              </wa-button>
                              <wa-button
                                size="s"
                                appearance="outlined"
                                onClick={() => setEditing(provider)}
                              >
                                Edit
                              </wa-button>
                              <RowMenu
                                label={`More actions for ${provider.displayName}`}
                                items={[
                                  { value: "delete", label: "Delete", icon: faTrash, danger: true },
                                ]}
                                onSelect={() => setDeleting(provider)}
                              />
                            </span>
                          </Td>
                        )}
                      </Row>
                    );
                  })}
                </tbody>
              </Table>
            )
          }
        </QueryView>
      </Section>

      <SocialProviderDialog
        open={adding || editing !== null}
        provider={latestOf(providers.data?.socialProviders, editing)}
        parent={project.name}
        issuer={project.issuer}
        onClose={() => {
          setAdding(false);
          setEditing(null);
        }}
        onCreated={(provider) => {
          setAdding(false);
          toast.success(
            provider.enabled
              ? `${provider.displayName} added. Its button is on the sign-in page now.`
              : `${provider.displayName} added, switched off. Test it, then turn it on.`,
          );
        }}
      />
      <DeleteSocialProvider
        provider={deleting}
        onClose={() => setDeleting(null)}
        onStale={changed.onError}
      />
    </>
  );
}
