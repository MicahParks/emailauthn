import { Code, ConnectError } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { QueryClient } from "@tanstack/react-query";
import { sentence } from "~/data/format";
import { ErrorInfoSchema } from "~/gen/google/rpc/error_details_pb";

export const transport = createConnectTransport({ baseUrl: "/api" });

const UNKNOWN = "Something went wrong. Try again.";

export function errorReason(error: unknown): string {
  if (!(error instanceof ConnectError)) return "";
  return error.findDetails(ErrorInfoSchema)[0]?.reason ?? "";
}

export function errorMessage(error: unknown): string {
  if (error instanceof ConnectError) {
    if (error.code === Code.Internal || error.code === Code.Unknown) {
      return "Something went wrong on our side. Try again.";
    }
    return said(error.rawMessage);
  }
  if (error instanceof Error) return said(error.message);
  return UNKNOWN;
}

function said(text: string): string {
  return text.trim() === "" ? UNKNOWN : sentence(text);
}

export function isUnauthenticated(error: unknown): boolean {
  return error instanceof ConnectError && error.code === Code.Unauthenticated;
}

export function isNotFound(error: unknown): boolean {
  return error instanceof ConnectError && error.code === Code.NotFound;
}

export function isDenied(error: unknown): boolean {
  return error instanceof ConnectError && error.code === Code.PermissionDenied;
}

export function errorMetadata(error: unknown, key: string): string {
  if (!(error instanceof ConnectError)) return "";
  return error.findDetails(ErrorInfoSchema)[0]?.metadata[key] ?? "";
}

export function isUnanswerable(error: unknown): boolean {
  return (
    error instanceof ConnectError &&
    (error.code === Code.NotFound || error.code === Code.InvalidArgument)
  );
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      refetchOnWindowFocus: true,
      retry: (failures, error) => {
        if (!(error instanceof ConnectError)) return failures < 2;
        return (
          failures < 2 && (error.code === Code.Unavailable || error.code === Code.DeadlineExceeded)
        );
      },
    },
  },
});
