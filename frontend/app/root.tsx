import { config } from "@fortawesome/fontawesome-svg-core";
import {
  isRouteErrorResponse,
  Links,
  Meta,
  Outlet,
  Scripts,
  ScrollRestoration,
  useLocation,
} from "react-router";

import "@fontsource-variable/space-grotesk";
import "@fontsource/ibm-plex-sans-condensed/500.css";
import "@fontsource/ibm-plex-sans-condensed/600.css";
import "@fontsource/ibm-plex-sans-condensed/700.css";
import "@fontsource/space-mono/400.css";
import "@fontsource/space-mono/700.css";
import "@awesome.me/webawesome-pro/dist/styles/themes/brutalist.css";
import "@awesome.me/webawesome-pro/dist/styles/color/palettes/rudimentary.css";
import "@awesome.me/webawesome-pro/dist/styles/color/variants/brand.css";
import "@awesome.me/webawesome-pro/dist/styles/utilities/scroll-lock.css";
import "./theme.css";
import "./app.css";

import type { Route } from "./+types/root";
import { THEME_SCRIPT } from "./ui/theme";

config.autoAddCss = false;

export function meta(): Route.MetaDescriptors {
  return [{ title: "EmailAuthn" }, { name: "robots", content: "noindex" }];
}

export function Layout({ children }: { children: React.ReactNode }) {
  const hosted = useLocation().pathname.startsWith("/auth/");
  return (
    <html
      lang="en"
      className="wa-theme-brutalist wa-palette-rudimentary wa-brand-indigo wa-light"
      suppressHydrationWarning
    >
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <meta name="color-scheme" content="light dark" />
        {!hosted && <link rel="icon" href="/favicon.svg" type="image/svg+xml" />}
        <script dangerouslySetInnerHTML={{ __html: THEME_SCRIPT }} />
        <Meta />
        <Links />
      </head>
      <body>
        {children}
        <ScrollRestoration />
        <Scripts />
      </body>
    </html>
  );
}

export default function Root() {
  return <Outlet />;
}

export function HydrateFallback() {
  return <div className="min-h-dvh bg-surface" />;
}

export function ErrorBoundary({ error }: Route.ErrorBoundaryProps) {
  const notFound = isRouteErrorResponse(error) && error.status === 404;
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col items-start justify-center gap-4 p-6">
      <h1 className="text-2xl font-semibold">
        {notFound ? "This page does not exist" : "Something broke"}
      </h1>
      <p className="text-quiet">
        {notFound
          ? "The link may be old, or the page may have moved."
          : "The page hit an error it could not recover from. Reloading usually fixes it."}
      </p>
      <a className="font-medium text-brand-text underline" href="/">
        Go to the start
      </a>
    </main>
  );
}
