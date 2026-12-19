"use client";

import { type Emailauthn, type EmailauthnOptions, createEmailauthn } from "@micahparks/emailauthn-web/core";
import { type ReactNode, createContext, createElement, useContext, useMemo } from "react";

export const ClientContext = createContext<Emailauthn | null>(null);

export type EmailauthnProviderProps = (EmailauthnOptions | { client: Emailauthn }) & { children?: ReactNode };

/**
 * Gives every component and hook below it one client. Pass the instance's `baseUrl` and a
 * `publishableKey`, or a `client` made with `createEmailauthn`. The client is made once per `baseUrl`,
 * `publishableKey`, and `storageKey`: the other options are read when it is made.
 */
export function EmailauthnProvider(props: EmailauthnProviderProps): ReactNode {
  const { children, ...rest } = props;
  const given = "client" in rest ? rest.client : null;
  const options = "client" in rest ? null : rest;
  const client = useMemo(
    () => given ?? createEmailauthn(options!),
    [given, options?.baseUrl, options?.publishableKey, options?.storageKey],
  );
  return createElement(ClientContext.Provider, { value: client }, children);
}

/** The client of the nearest `<EmailauthnProvider>`. */
export function useEmailauthn(): Emailauthn {
  const client = useContext(ClientContext);
  if (!client) throw new Error("No <EmailauthnProvider> is above this component.");
  return client;
}
