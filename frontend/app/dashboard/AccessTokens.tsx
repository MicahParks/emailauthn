import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import { timestampFromDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faKeySkeleton } from "@fortawesome/sharp-regular-svg-icons/faKeySkeleton";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { formatDate, isPast } from "~/api/time";
import { useRefresh } from "~/dashboard/context";
import { DAY } from "~/data/range";
import type { PersonalAccessToken } from "~/gen/emailauthn/admin/v1/account_pb";
import { PersonalAccessTokenService } from "~/gen/emailauthn/admin/v1/personal_access_token_service_pb";
import { PersonalAccessTokenService as TokenCreation } from "~/gen/emailauthn/dashboard/v1/personal_access_token_service_pb";
import { Code } from "~/ui/Code";
import { Confirm } from "~/ui/Confirm";
import { FormDialog } from "~/ui/FormDialog";
import { inputValue, useSeed } from "~/ui/form";
import { EmptyState, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { SecretReveal } from "~/ui/SecretReveal";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";
import { SignInAgainButton, SignInFailure, isStaleSignIn } from "./SignInAgain";

const CLOCK_SKEW_MS = 600_000;
const NEVER = "never";
const DEFAULT_EXPIRY = "90";
const EXPIRIES: [value: string, label: string][] = [
  ["30", "30 days"],
  ["90", "90 days"],
  ["180", "180 days"],
  ["365", "1 year"],
  [NEVER, "Never"],
];

function expireTime(choice: string, now = Date.now()): Timestamp | undefined {
  if (choice === NEVER) return undefined;
  return timestampFromDate(new Date(now + Number(choice) * DAY - CLOCK_SKEW_MS));
}

function NewToken({
  open,
  parent,
  onClose,
  onCreated,
}: {
  open: boolean;
  parent: string;
  onClose: () => void;
  onCreated: (token: PersonalAccessToken) => void;
}) {
  const refresh = useRefresh();
  const [name, setName] = useState("");
  const [access, setAccess] = useState("write");
  const [expiry, setExpiry] = useState(DEFAULT_EXPIRY);
  const create = useMutation(TokenCreation.method.createPersonalAccessToken, {
    onSuccess: async (response) => {
      await refresh();
      if (response.personalAccessToken) onCreated(response.personalAccessToken);
    },
  });
  useSeed(open, undefined, () => {
    setName("");
    setAccess("write");
    setExpiry(DEFAULT_EXPIRY);
    create.reset();
  });

  return (
    <FormDialog
      label="New access token"
      open={open}
      submitLabel="Create token"
      pending={create.isPending}
      gap="gap-4"
      action={isStaleSignIn(create.error) && <SignInAgainButton />}
      onSubmit={() =>
        create.mutate({
          parent,
          personalAccessToken: {
            displayName: name.trim(),
            readOnly: access === "read",
            expireTime: expireTime(expiry),
          },
        })
      }
      onClose={onClose}
    >
      <wa-input
        label="Name"
        hint="Where it will be used, such as “Terraform” or “CI”. Shown in the security log beside what it does."
        required
        maxlength={100}
        autocomplete="off"
        value={name}
        onInput={(event) => setName(inputValue(event))}
      />
      <wa-radio-group
        label="Access"
        value={access}
        onChange={(event) => setAccess(inputValue(event))}
      >
        <wa-radio value="write">
          <strong className="font-medium">Read and change</strong>: everything your roles allow, in
          every project you are in.
        </wa-radio>
        <wa-radio value="read">
          <strong className="font-medium">Read only</strong>: every change is refused.
        </wa-radio>
      </wa-radio-group>
      <wa-select
        label="Expires after"
        hint="A token that expires limits what a leak can do. Never is for a machine you cannot reach to rotate it."
        value={expiry}
        onChange={(event) => setExpiry(inputValue(event))}
      >
        {EXPIRIES.map(([value, label]) => (
          <wa-option key={value} value={value}>
            {label}
          </wa-option>
        ))}
      </wa-select>
      <SignInFailure error={create.error} action="A token is created" />
    </FormDialog>
  );
}

export function AccessTokens({ account }: { account: string }) {
  const refresh = useRefresh();
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<PersonalAccessToken | null>(null);
  const [revoking, setRevoking] = useState<PersonalAccessToken | null>(null);
  const tokens = useQuery(
    PersonalAccessTokenService.method.listPersonalAccessTokens,
    { parent: account },
    { enabled: account !== "" },
  );
  const revoke = useMutation(PersonalAccessTokenService.method.deletePersonalAccessToken, {
    onSuccess: async () => {
      await refresh();
      setRevoking(null);
      toast.success("Token revoked. It stopped working immediately.");
    },
    onError: (error) => toast.error(error),
  });
  const newButton = (
    <wa-button appearance="outlined" onClick={() => setCreating(true)}>
      <FontAwesomeIcon slot="start" icon={faPlus} />
      New token
    </wa-button>
  );

  return (
    <Section
      title="Access tokens"
      description="A personal access token lets a script or a tool such as Terraform call the management API as you, with your role in each project. What it does is recorded in the security log under your name."
      actions={newButton}
      flush
    >
      <QueryView query={tokens} rows={2}>
        {(data) =>
          data.personalAccessTokens.length === 0 ? (
            <EmptyState icon={faKeySkeleton} title="No access tokens">
              Create one when something other than a browser needs to manage this instance for you.
            </EmptyState>
          ) : (
            <Table label="Access tokens">
              <thead>
                <tr>
                  <Th>Name</Th>
                  <Th>Access</Th>
                  <Th>Created</Th>
                  <Th>Last used</Th>
                  <Th>Expires</Th>
                  <ThActions />
                </tr>
              </thead>
              <tbody>
                {data.personalAccessTokens.map((token) => (
                  <Row key={token.name}>
                    <Td>
                      <div className="max-w-64 font-medium wrap-break-word">
                        {token.displayName}
                      </div>
                      <div className="font-mono text-xs text-quiet">{token.prefix}…</div>
                    </Td>
                    <Td>
                      <wa-badge
                        variant={token.readOnly ? "neutral" : "warning"}
                        appearance="filled"
                      >
                        {token.readOnly ? "Read only" : "Read and change"}
                      </wa-badge>
                    </Td>
                    <Td>
                      <Time value={token.createTime} />
                    </Td>
                    <Td>
                      <Time value={token.lastUseTime} fallback="Never" />
                    </Td>
                    <Td className="whitespace-nowrap">
                      {isPast(token.expireTime) ? (
                        <wa-badge variant="danger" appearance="filled">
                          Expired {formatDate(token.expireTime)}
                        </wa-badge>
                      ) : token.expireTime ? (
                        formatDate(token.expireTime)
                      ) : (
                        <span className="text-quiet">Never</span>
                      )}
                    </Td>
                    <Td className="text-right">
                      <wa-button
                        size="s"
                        appearance="outlined"
                        variant="danger"
                        onClick={() => setRevoking(token)}
                      >
                        <span className="sr-only">Revoke {token.displayName}</span>
                        <span aria-hidden="true">Revoke</span>
                      </wa-button>
                    </Td>
                  </Row>
                ))}
              </tbody>
            </Table>
          )
        }
      </QueryView>

      <NewToken
        open={creating}
        parent={account}
        onClose={() => setCreating(false)}
        onCreated={(token) => {
          setCreating(false);
          setCreated(token);
        }}
      />

      <SecretReveal
        open={created !== null}
        title={`Token “${created?.displayName ?? ""}” created`}
        label="access token"
        secret={created?.secret ?? ""}
        onClose={() => setCreated(null)}
      >
        <p className="text-sm text-quiet">
          Send it as <Code>Authorization: Bearer</Code> to the management API. Keep it out of source
          control.
        </p>
      </SecretReveal>

      <Confirm
        open={revoking !== null}
        title={`Revoke ${revoking?.displayName ?? "this token"}?`}
        confirmLabel="Revoke token"
        danger
        pending={revoke.isPending}
        onConfirm={() => revoking && revoke.mutate({ name: revoking.name })}
        onClose={() => setRevoking(null)}
      >
        Whatever uses it is refused from its next call. A revoked token cannot be restored: create a
        new one instead.
      </Confirm>
    </Section>
  );
}
