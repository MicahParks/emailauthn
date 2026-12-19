import type { Account } from "../../core/account.js";
import type { ProjectConfig } from "../../core/config.js";
import type { Strings } from "../../core/i18n/index.js";
import type { Passkeys } from "../../core/passkeys.js";
import type { SessionManager } from "../../core/session.js";
import type { SessionUser } from "../../core/token.js";
import type { FlowIntent, User } from "../../core/wire.js";
import type { Child } from "../dom.js";

/** What the profile gives a section. */
export interface ProfileContext {
  readonly text: Strings;
  readonly locale: string;
  readonly config: ProjectConfig;
  /** The signed-in user as its access token names it. */
  readonly me: SessionUser;
  /** The user as the instance holds it: its addresses and what it has to sign in with. */
  readonly user: User;
  readonly account: Account;
  readonly session: SessionManager;
  /** The browser's WebAuthn, or null where passkeys cannot be used. */
  readonly passkeys: Passkeys | null;
  /**
   * True when the page holds no access token, as with a backend exchange that keeps it: the account can be
   * shown from the session, and nothing about it changed.
   */
  readonly limited: boolean;
  /**
   * Makes a call for the user. One the project guards with a recent sign-in asks the user to prove who it
   * is first; a failure shows in the section and answers undefined.
   */
  run<Result>(work: () => Promise<Result>): Promise<Result | undefined>;
  /**
   * `run`, for a call that changes the account: the account is read again and the section says `done`.
   * Work that answers false did not happen, as when the user closed a dialog.
   */
  change(work: () => Promise<unknown>, done?: string): Promise<void>;
  /** Proves an address with an emailed code or link, in a dialog, to add it or to replace the primary; true once proven. */
  proveEmail(
    intent: Extract<FlowIntent, "FLOW_INTENT_VERIFY_EMAIL" | "FLOW_INTENT_CHANGE_EMAIL">,
    address: string,
  ): Promise<boolean>;
  /** Shows recovery codes until the user says they are saved. */
  showCodes(codes: readonly string[]): Promise<void>;
  /** Leaves the page to link an account at a social provider; the page finishes it on return. */
  link(provider: string): Promise<void>;
}

/** One block of the profile: a heading and what it manages. */
export interface ProfileSection {
  readonly id: string;
  title(text: Strings, config: ProjectConfig): string;
  /** False when the project turned off what the section manages. */
  shown?(context: Pick<ProfileContext, "config" | "user">): boolean;
  /** What the section lists, read when the profile loads and after every change. */
  load?(context: Pick<ProfileContext, "account">): Promise<unknown>;
  render(context: ProfileContext, loaded: unknown): Child[];
}
