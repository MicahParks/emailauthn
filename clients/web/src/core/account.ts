import type { Emailauthn } from "./client.js";
import { EmailauthnError, notSignedIn } from "./errors.js";
import { type Passkeys, passkeyCancelled } from "./passkeys.js";
import { browserStorage } from "./storage.js";
import {
  type BeginPasskeyRegistrationResponse,
  type BeginTotpEnrollmentResponse,
  type ChangePasswordRequest,
  type ConfirmTotpEnrollmentRequest,
  type FinishPasskeyRegistrationRequest,
  type GetUserResponse,
  type ListPasskeysResponse,
  type ListSessionsRequest,
  type ListSessionsResponse,
  type ListSocialIdentitiesResponse,
  type Passkey,
  type RecoveryCodesResponse,
  type RevokeUserSessionsRequest,
  type Session,
  type SocialIdentity,
  type TotpEnrollment,
  type UpdatePasskeyRequest,
  type User,
  procedures,
} from "./wire.js";

/**
 * What the signed-in user does to its own account, each call made with its access token. A call the
 * project guards with a recent sign-in fails with `REAUTHENTICATION_REQUIRED`: `stepUpFor` reads what it
 * asks, the caller runs a `reauthenticate` flow on `userFlowBackend`, and calls again.
 */
export interface Account {
  /** The user with its addresses and what it has to sign in with. */
  user(): Promise<User>;
  removeEmail(name: string): Promise<void>;
  makeEmailPrimary(name: string): Promise<void>;
  /** Changes the password with the current one, or sets one without it after a recent sign-in. Signs the user's other sessions out. */
  setPassword(newPassword: string, currentPassword?: string): Promise<void>;
  removePassword(): Promise<void>;
  beginTotp(): Promise<TotpEnrollment>;
  /** Turns the authenticator app on; answers recovery codes when it is the user's first second factor. */
  confirmTotp(code: string): Promise<string[]>;
  removeTotp(): Promise<void>;
  /** Replaces the user's recovery codes. */
  newRecoveryCodes(): Promise<string[]>;
  passkeys(): Promise<Passkey[]>;
  /** Creates a passkey in the browser and stores it; undefined when the user closed the browser's dialog. */
  addPasskey(browser: Passkeys): Promise<string[] | undefined>;
  renamePasskey(name: string, displayName: string): Promise<void>;
  removePasskey(name: string): Promise<void>;
  socialIdentities(): Promise<SocialIdentity[]>;
  removeSocialIdentity(name: string): Promise<void>;
  sessions(): Promise<Session[]>;
  revokeSession(name: string): Promise<void>;
  /** Signs out every session of the user but this one. */
  revokeOtherSessions(): Promise<void>;
}

/** What a call asks before it may be made: a sign-in this recent, at this assurance level. */
export interface StepUp {
  /** 1, or 2 when the user has a second factor to show. */
  aal: number;
}

export function stepUpFor(error: unknown): StepUp | null {
  if (!(error instanceof EmailauthnError) || error.reason !== "REAUTHENTICATION_REQUIRED") return null;
  return { aal: Number(error.metadata["required_aal"]) || 1 };
}

export function createAccount(client: Emailauthn): Account {
  const call = <Response>(procedure: string, request: object) => client.asUser<Response>(procedure, request);
  const me = (): string => {
    const name = client.session.getState().user?.name;
    if (!name) throw notSignedIn();
    return name;
  };
  return {
    user: async () => (await call<GetUserResponse>(procedures.getUser, { name: me() })).user ?? {},
    removeEmail: (name) => call(procedures.deleteUserEmail, { name }),
    makeEmailPrimary: (name) => call(procedures.setPrimaryUserEmail, { name }),
    setPassword: async (newPassword, currentPassword) =>
      call(procedures.changePassword, {
        user: me(),
        newPassword,
        ...(currentPassword && { currentPassword }),
        revokeOtherSessions: true,
      } satisfies ChangePasswordRequest),
    removePassword: async () => call(procedures.deleteUserPassword, { user: me() }),
    beginTotp: async () =>
      (await call<BeginTotpEnrollmentResponse>(procedures.beginTotpEnrollment, { parent: me() })).enrollment ?? {},
    confirmTotp: async (code) => {
      const request: ConfirmTotpEnrollmentRequest = { parent: me(), code };
      return (await call<RecoveryCodesResponse>(procedures.confirmTotpEnrollment, request)).recoveryCodes ?? [];
    },
    removeTotp: async () => call(procedures.deleteTotpFactor, { name: `${me()}/totpFactor` }),
    newRecoveryCodes: async () =>
      (await call<RecoveryCodesResponse>(procedures.regenerateRecoveryCodes, { parent: me() })).recoveryCodes ?? [],
    passkeys: async () => (await call<ListPasskeysResponse>(procedures.listPasskeys, { parent: me() })).passkeys ?? [],
    addPasskey: async (browser) => {
      const begun = await call<BeginPasskeyRegistrationResponse>(procedures.beginPasskeyRegistration, {
        parent: me(),
      });
      let credential: string;
      try {
        credential = await browser.create(begun.creationOptions ?? "");
      } catch (error) {
        if (passkeyCancelled(error)) return undefined;
        throw error;
      }
      const request: FinishPasskeyRegistrationRequest = { registration: begun.registration ?? "", credential };
      return (await call<RecoveryCodesResponse>(procedures.finishPasskeyRegistration, request)).recoveryCodes ?? [];
    },
    renamePasskey: (name, displayName) =>
      call(procedures.updatePasskey, {
        passkey: { name, displayName },
        updateMask: "displayName",
      } satisfies UpdatePasskeyRequest),
    removePasskey: (name) => call(procedures.deletePasskey, { name }),
    socialIdentities: async () =>
      (await call<ListSocialIdentitiesResponse>(procedures.listSocialIdentities, { parent: me() })).socialIdentities ??
      [],
    removeSocialIdentity: (name) => call(procedures.deleteSocialIdentity, { name }),
    sessions: async () => {
      const request: ListSessionsRequest = { parent: me(), pageSize: 50 };
      return (await call<ListSessionsResponse>(procedures.listSessions, request)).sessions ?? [];
    },
    revokeSession: (name) => call(procedures.revokeSession, { name }),
    revokeOtherSessions: async () =>
      call(procedures.revokeUserSessions, { user: me(), keepCurrent: true } satisfies RevokeUserSessionsRequest),
  };
}

const linkWindowMs = 15 * 60_000;

function linkKey(client: Emailauthn): string {
  return `${client.options.storageKey}:link`;
}

function noted(client: Emailauthn): string | null {
  try {
    const note = JSON.parse(browserStorage("sessionStorage")?.getItem(linkKey(client)) ?? "null") as {
      flow?: string;
      until?: number;
    };
    return typeof note?.flow === "string" && Number(note.until) > Date.now() ? note.flow : null;
  } catch {
    return null;
  }
}

/**
 * The flow this tab left the page on to link a social account. While one is noted, the `flow_result` a
 * provider's return carries is the profile's to finish, and no sign-in's.
 */
export const pendingLink = {
  note(client: Emailauthn, flow: string): void {
    browserStorage("sessionStorage")?.setItem(
      linkKey(client),
      JSON.stringify({ flow, until: Date.now() + linkWindowMs }),
    );
  },
  has(client: Emailauthn): boolean {
    return noted(client) !== null;
  },
  /** The noted flow, forgotten as it is read. */
  take(client: Emailauthn): string | null {
    const flow = noted(client);
    browserStorage("sessionStorage")?.removeItem(linkKey(client));
    return flow;
  },
};
