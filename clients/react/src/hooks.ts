"use client";

import {
  type SessionManager,
  type SessionState,
  type SessionStatus,
  type SessionUser,
  loadingState,
} from "@micahparks/emailauthn-web/core";
import { type ReactNode, useMemo, useSyncExternalStore } from "react";

import { useEmailauthn } from "./provider.js";

export interface UseSession extends SessionState {
  /** A valid access token for your backend, refreshed first when it is about to expire; null when signed out. */
  getAccessToken: SessionManager["getAccessToken"];
  /** `fetch` with the access token as a bearer token. */
  fetch: SessionManager["fetch"];
  signOut: SessionManager["signOut"];
}

const serverState = (): SessionState => loadingState;
const serverStatus = (): SessionStatus => "loading";
const serverUser = (): null => null;

/** The session, and what acts on it. On the server and until the stored session is read, `status` is `"loading"`. */
export function useSession(): UseSession {
  const { session } = useEmailauthn();
  const state = useSyncExternalStore(session.subscribe, session.getState, serverState);
  return useMemo(
    () => ({ ...state, getAccessToken: session.getAccessToken, fetch: session.fetch, signOut: session.signOut }),
    [state, session],
  );
}

/** The signed-in user; null while loading and when signed out. */
export function useUser(): SessionUser | null {
  const { session } = useEmailauthn();
  return useSyncExternalStore(session.subscribe, () => session.getState().user, serverUser);
}

function useStatus(): SessionStatus {
  const { session } = useEmailauthn();
  return useSyncExternalStore(session.subscribe, () => session.getState().status, serverStatus);
}

/** Renders its children only while a user is signed in. */
export function SignedIn({ children }: { children?: ReactNode }): ReactNode {
  return useStatus() === "signed-in" ? children : null;
}

/** Renders its children only once it is known that no user is signed in. */
export function SignedOut({ children }: { children?: ReactNode }): ReactNode {
  return useStatus() === "signed-out" ? children : null;
}
