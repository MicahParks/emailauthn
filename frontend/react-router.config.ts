import type { Config } from "@react-router/dev/config";
import { writeSelfHostedAssets } from "./scripts/self-hosted-assets";
import { docsPaths } from "../docs/routes.mts";

export default {
  ssr: false,
  prerender: [...docsPaths(), "/auth/login", "/auth/verify", "/auth/logout"],
  buildEnd: async ({ reactRouterConfig }) => {
    writeSelfHostedAssets(`${reactRouterConfig.buildDirectory}/client`);
  },
} satisfies Config;
