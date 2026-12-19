"use client";

export {
  type SignInProps,
  type UserButtonProps,
  type UserProfileProps,
  SignIn,
  UserButton,
  UserProfile,
} from "./elements.js";
export { type UseSession, SignedIn, SignedOut, useSession, useUser } from "./hooks.js";
export { type EmailauthnProviderProps, EmailauthnProvider, useEmailauthn } from "./provider.js";
export {
  type BackendExchange,
  type Completion,
  type Emailauthn,
  type EmailauthnOptions,
  type FlowBackend,
  type FlowError,
  type SessionState,
  type SessionStatus,
  type SessionUser,
  type Strings,
  EmailauthnError,
  backendExchange,
  createEmailauthn,
} from "@micahparks/emailauthn-web/core";
