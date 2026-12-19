import grotesk from "@fontsource-variable/space-grotesk/files/space-grotesk-latin-wght-normal.woff2?url";
import plexBold from "@fontsource/ibm-plex-sans-condensed/files/ibm-plex-sans-condensed-latin-700-normal.woff2?url";
import mono from "@fontsource/space-mono/files/space-mono-latin-400-normal.woff2?url";
import monoBold from "@fontsource/space-mono/files/space-mono-latin-700-normal.woff2?url";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { Logo } from "~/ui/Logo";
import { SchemeToggle } from "~/ui/SchemeToggle";
import { DOCS_PATH } from "~/site";

export function siteLinks() {
  return [grotesk, plexBold, mono, monoBold].map((href) => ({
    rel: "preload",
    href,
    as: "font",
    type: "font/woff2",
    crossOrigin: "anonymous" as const,
  }));
}

export function SitePage({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col bg-surface text-body">
      <noscript>
        <style>
          {"body :not(:defined) { visibility: visible; } .scheme-toggle { display: none; }"}
        </style>
      </noscript>
      <header className="sticky top-0 z-20 bg-surface text-body line-b">
        <a
          href="#main"
          className="sr-only focus:not-sr-only focus:absolute focus:top-3 focus:left-3 focus:z-30 focus:bg-raised focus:px-3 focus:py-2 focus:text-sm focus:font-medium"
        >
          Skip to content
        </a>
        <div className="mx-auto flex h-16 w-full max-w-[96rem] items-center justify-between gap-2 px-5 sm:px-8">
          <Link to="/" aria-label="EmailAuthn home" className="text-lg">
            <Logo compact />
          </Link>
          <nav aria-label="Site" className="flex items-center gap-x-6 max-[24rem]:gap-x-4">
            <Link
              to={DOCS_PATH}
              className="py-1 font-medium underline-offset-[0.3em] hover:underline"
            >
              Docs
            </Link>
            <Link to="/dashboard" className="button button-s button-brand min-h-9">
              Dashboard
            </Link>
            <SchemeToggle />
          </nav>
        </div>
      </header>
      <main id="main" className="flex-1">
        {children}
      </main>
    </div>
  );
}
