import { ConnectError } from "@connectrpc/connect";
import { ErrorReason, ErrorReasonSchema } from "./gen/emailauthn/v1/error_reason_pb.js";
import { ErrorInfoSchema } from "./gen/google/rpc/error_details_pb.js";

export const errorDomain = "emailauthn.com";

export function reasonOf(error: unknown): ErrorReason {
  if (error === undefined || error === null) {
    return ErrorReason.UNSPECIFIED;
  }
  for (const info of ConnectError.from(error).findDetails(ErrorInfoSchema)) {
    if (info.domain !== errorDomain) {
      continue;
    }
    const value = ErrorReasonSchema.values.find((v) => v.name === `ERROR_REASON_${info.reason}`);
    return value?.number ?? ErrorReason.UNSPECIFIED;
  }
  return ErrorReason.UNSPECIFIED;
}
