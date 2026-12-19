import { index, layout, route, type RouteConfig } from "@react-router/dev/routes";
import { docsRoutes } from "../../docs/routes.mts";

export default [
  index("routes/start.tsx"),
  docsRoutes("routes/docs.tsx", "../../docs"),
  route("setup/:step?", "routes/setup.tsx"),
  layout("routes/app.tsx", [
    route("login", "routes/login.tsx"),
    route("auth/login", "routes/hosted-login.tsx"),
    route("auth/verify", "routes/hosted-verify.tsx"),
    route("auth/logout", "routes/hosted-logout.tsx"),
    route("dashboard", "routes/dashboard.tsx", [
      route("connect", "routes/connect.tsx"),
      layout("routes/instance-layout.tsx", [
        index("routes/projects.tsx"),
        route("security", "routes/instance-security.tsx"),
        route("system-email", "routes/system-email.tsx"),
        route("account", "routes/account.tsx"),
        route("instance", "routes/instance.tsx"),
      ]),
      route("projects/:project", "routes/project.tsx", [
        index("routes/project-overview.tsx"),
        route("users", "routes/project-users.tsx"),
        route("users/:user", "routes/project-user.tsx"),
        route("groups", "routes/project-groups.tsx"),
        route("groups/:group", "routes/project-group.tsx"),
        route("security", "routes/project-security.tsx"),
        route("emails", "routes/project-emails.tsx"),
        route("keys", "routes/project-keys.tsx"),
        route("webhooks", "routes/project-webhooks.tsx"),
        route("oidc", "routes/project-oidc.tsx"),
        route("oidc/:client", "routes/project-oidc-client.tsx"),
        route("signing-keys", "routes/project-signing-keys.tsx"),
        route("sign-in", "routes/project-sign-in.tsx"),
        route("social-providers", "routes/project-social-providers.tsx"),
        route("provider", "routes/project-provider.tsx"),
        route("design", "routes/project-design.tsx"),
        route("abuse", "routes/project-abuse.tsx"),
        route("settings", "routes/project-settings.tsx"),
        route("team", "routes/project-team.tsx"),
      ]),
    ]),
  ]),
  route("*", "routes/missing.tsx"),
] satisfies RouteConfig;
