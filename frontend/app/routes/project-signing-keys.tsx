import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faArrowsRotate } from "@fortawesome/sharp-regular-svg-icons/faArrowsRotate";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import { formatInstant } from "~/api/time";
import {
  SigningKeyAlgorithm,
  SigningKeyState,
  type SigningKey,
} from "~/gen/emailauthn/admin/v1/signing_key_pb";
import { SigningKeyService } from "~/gen/emailauthn/admin/v1/signing_key_service_pb";
import { CodeBlock, prettyJson } from "~/ui/CodeBlock";
import { CopyValue } from "~/ui/CopyValue";
import { Dialog } from "~/ui/Dialog";
import { FormDialog } from "~/ui/FormDialog";
import { Failure } from "~/ui/Failure";
import { inputValue } from "~/ui/form";
import { Definition, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";
import { PAGE_DOCS } from "~/site";

const algorithms: [algorithm: SigningKeyAlgorithm, name: string, meaning: string][] = [
  [SigningKeyAlgorithm.RS256, "RS256", "verified by every JWT and OpenID Connect library"],
  [SigningKeyAlgorithm.ES256, "ES256", "ECDSA P-256: small keys and signatures, widely verified"],
  [SigningKeyAlgorithm.EDDSA, "EdDSA", "smaller and faster; check that your verifier supports it"],
];

const states: Partial<
  Record<
    SigningKeyState,
    { label: string; variant: "brand" | "success" | "warning" | "neutral"; meaning: string }
  >
> = {
  [SigningKeyState.PENDING]: {
    label: "Pending",
    variant: "brand",
    meaning: "Published; signs nothing yet.",
  },
  [SigningKeyState.ACTIVE]: { label: "Active", variant: "success", meaning: "Signs new tokens." },
  [SigningKeyState.RETIRING]: {
    label: "Retiring",
    variant: "warning",
    meaning: "Signs nothing new; tokens it signed still verify.",
  },
  [SigningKeyState.RETIRED]: {
    label: "Retired",
    variant: "neutral",
    meaning: "Verifies nothing.",
  },
};

function algorithmName(algorithm: SigningKeyAlgorithm): string {
  return algorithms.find(([value]) => value === algorithm)?.[1] ?? "Unknown";
}

export default function ProjectSigningKeys() {
  const { project, isAdmin } = useProject();
  const refresh = useRefresh();
  const [rotating, setRotating] = useState(false);
  const [algorithm, setAlgorithm] = useState(SigningKeyAlgorithm.RS256);
  const [viewing, setViewing] = useState<SigningKey | null>(null);

  const keys = useQuery(SigningKeyService.method.listSigningKeys, { parent: project.name });

  const rotate = useMutation(SigningKeyService.method.rotateSigningKey, {
    onSuccess: async (data) => {
      await refresh();
      setRotating(false);
      toast.success(
        `New key published. It signs new tokens from ${formatInstant(data.signingKey?.activateTime)}.`,
      );
    },
  });

  const current = keys.data?.signingKeys.find((key) => key.state === SigningKeyState.ACTIVE);
  const waiting = keys.data?.signingKeys.some((key) => key.state === SigningKeyState.PENDING);
  const submit = () => {
    rotate.mutate({ parent: project.name, algorithm });
  };

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.signingKeys}
        title="Signing keys"
        description="The keys that sign this project's access tokens and ID tokens. Whoever verifies a token reads the public halves from the JWKS URL."
        actions={
          isAdmin && (
            <wa-button
              variant="brand"
              onClick={() => {
                rotate.reset();
                setAlgorithm(current?.algorithm ?? SigningKeyAlgorithm.RS256);
                setRotating(true);
              }}
            >
              <FontAwesomeIcon slot="start" icon={faArrowsRotate} />
              Rotate key
            </wa-button>
          )
        }
      />

      <Section title="Keys" flush>
        <QueryView query={keys}>
          {(data) => (
            <Table label="Signing keys">
              <thead>
                <tr>
                  <Th>Key</Th>
                  <Th>State</Th>
                  <Th>Created</Th>
                  <Th className="text-right">
                    <span className="sr-only">Actions</span>
                  </Th>
                </tr>
              </thead>
              <tbody>
                {data.signingKeys.map((key) => {
                  const state = states[key.state];
                  return (
                    <Row key={key.name}>
                      <Td>
                        <div className="w-max">
                          <CopyValue value={key.keyId} label="key ID" />
                        </div>
                        <div className="mt-1 text-xs text-quiet">
                          {algorithmName(key.algorithm)}
                        </div>
                      </Td>
                      <Td className="min-w-56">
                        <wa-badge variant={state?.variant ?? "neutral"} appearance="filled">
                          {state?.label ?? "Unknown"}
                        </wa-badge>
                        <div className="mt-1 text-xs text-quiet">
                          {state?.meaning}
                          {key.state === SigningKeyState.PENDING && key.activateTime && (
                            <>
                              {" "}
                              Starts signing <Time value={key.activateTime} />.
                            </>
                          )}
                          {key.retireTime && key.state !== SigningKeyState.ACTIVE && (
                            <>
                              {" "}
                              {key.state === SigningKeyState.RETIRING ? "Leaves" : "Left"} the key
                              set <Time value={key.retireTime} />.
                            </>
                          )}
                        </div>
                      </Td>
                      <Td>
                        <Time value={key.createTime} />
                      </Td>
                      <Td className="text-right">
                        <wa-button size="s" appearance="outlined" onClick={() => setViewing(key)}>
                          Public key
                        </wa-button>
                      </Td>
                    </Row>
                  );
                })}
              </tbody>
            </Table>
          )}
        </QueryView>
      </Section>

      <Section
        title="Key set"
        description="Pending, active, and retiring keys are published here. A verifier that reads this URL has a new key before it signs anything."
      >
        <dl>
          <Definition term="JWKS">
            <CopyValue value={project.jwksUri} label="JWKS URL" wrap />
          </Definition>
        </dl>
      </Section>

      <FormDialog
        label="Rotate the signing key"
        open={rotating}
        submitLabel="Rotate key"
        pending={rotate.isPending}
        onSubmit={submit}
        onClose={() => setRotating(false)}
      >
        <wa-radio-group
          label="Algorithm of the new key"
          value={String(algorithm)}
          onChange={(event) => setAlgorithm(Number(inputValue(event)))}
        >
          {algorithms.map(([value, name, meaning]) => (
            <wa-radio key={value} value={String(value)}>
              {name}: {meaning}
              {value === current?.algorithm && " (in use now)"}
            </wa-radio>
          ))}
        </wa-radio-group>
        <div className="flex flex-col gap-2 text-sm text-pretty">
          <p>
            The new key joins the key set now and signs every token from five minutes later, so
            verifiers that cache the key set have it first. The current key keeps verifying until
            the tokens it signed have expired, then leaves the key set.
          </p>
          {waiting && <p>A key is already waiting to sign. The new key replaces it.</p>}
          <p>
            Verifiers that read the JWKS URL pick the new key up on their own. Give the new public
            key to anything that pins one before it starts signing.
          </p>
        </div>
        <Failure error={rotate.error} />
      </FormDialog>

      <Dialog label="Public key" open={viewing !== null} onClose={() => setViewing(null)}>
        <div className="flex flex-col gap-4">
          <p className="text-sm text-quiet">The public half as a JWK. It is safe to share.</p>
          <CodeBlock code={prettyJson(viewing?.publicJwk ?? "")} label="public JWK" />
        </div>
        <wa-button slot="footer" appearance="outlined" onClick={() => setViewing(null)}>
          Close
        </wa-button>
      </Dialog>
    </>
  );
}
