import "@awesome.me/webawesome-pro/dist/components/toast/toast.js";
import type WaToast from "@awesome.me/webawesome-pro/dist/components/toast/toast.js";
import { errorMessage } from "~/api/transport";

let stack: WaToast | null = null;

export function Toaster() {
  return (
    <wa-toast
      placement="top-end"
      ref={(element: WaToast | null) => {
        stack = element;
      }}
    />
  );
}

export const toast = {
  success(message: string) {
    stack?.create(message, { variant: "success", duration: 5000 });
  },
  error(error: unknown) {
    const message = typeof error === "string" ? error : errorMessage(error);
    stack?.create(message, { variant: "danger", duration: 8000 });
  },
};
