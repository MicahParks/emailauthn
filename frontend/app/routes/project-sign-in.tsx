import { PAGE_DOCS } from "~/site";
import { useQuery } from "@connectrpc/connect-query";
import { useProject } from "~/dashboard/context";
import { SignInPolicyService } from "~/gen/emailauthn/admin/v1/sign_in_policy_service_pb";
import { SocialProviderService } from "~/gen/emailauthn/admin/v1/social_provider_service_pb";
import { AdminNote } from "~/settings/notes";
import { PolicyForm } from "~/settings/PolicyForm";
import { PageHeader } from "~/ui/Page";
import { QueryView } from "~/ui/Query";

export default function ProjectSignIn() {
  const { project, isAdmin } = useProject();
  const policy = useQuery(SignInPolicyService.method.getSignInPolicy, {
    name: `${project.name}/signInPolicy`,
  });
  const social = useQuery(
    SocialProviderService.method.listSocialProviders,
    { parent: project.name },
    { enabled: isAdmin },
  );
  const providers = (social.data?.socialProviders ?? [])
    .filter((provider) => provider.enabled)
    .map((provider) => provider.displayName);

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.signInMethods}
        title="Sign-in methods"
        description="How this project's users prove who they are. Nothing changes until you save, and a saved change applies from the next sign-in."
      />
      <AdminNote />
      <QueryView query={policy} rows={6}>
        {(data) =>
          data.signInPolicy && (
            <PolicyForm
              policy={data.signInPolicy}
              providers={providers}
              providersKnown={social.data !== undefined}
            />
          )
        }
      </QueryView>
    </>
  );
}
