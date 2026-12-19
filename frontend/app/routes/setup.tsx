import { TransportProvider } from "@connectrpc/connect-query";
import { QueryClientProvider } from "@tanstack/react-query";
import { replace } from "react-router";
import { queryClient } from "~/api/transport";
import { Setup } from "~/setup/Setup";
import { holdToken, TOKEN_PARAM, transport } from "~/setup/token";
import type { Route } from "./+types/setup";

export function meta() {
  return [{ title: "Setup — EmailAuthn" }];
}

export function clientLoader({ request }: Route.ClientLoaderArgs) {
  const url = new URL(request.url);
  const token = url.searchParams.get(TOKEN_PARAM);
  if (token === null) return null;
  if (token !== "") holdToken(token);
  url.searchParams.delete(TOKEN_PARAM);
  return replace(`${url.pathname}${url.search}`);
}

export default function SetupRoute() {
  return (
    <TransportProvider transport={transport}>
      <QueryClientProvider client={queryClient}>
        <Setup />
      </QueryClientProvider>
    </TransportProvider>
  );
}
