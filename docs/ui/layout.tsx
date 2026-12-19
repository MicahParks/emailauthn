import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/drawer/drawer.js";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faArrowLeft } from "@fortawesome/sharp-regular-svg-icons/faArrowLeft";
import { faArrowRight } from "@fortawesome/sharp-regular-svg-icons/faArrowRight";
import { faBars } from "@fortawesome/sharp-regular-svg-icons/faBars";
import { useCallback, useEffect, useState } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { groups } from "virtual:docs/pages";

import { PageActions } from "./actions";
import { BreakableWords } from "./breakable";
import { SearchButton, SearchDialog } from "./search";
import "./docs.css";

const pages = groups.flatMap((group) =>
  group.pages.map((page) => ({ ...page, group: group.group })),
);

export type DocsPageInfo = (typeof pages)[number];

export function pagePath(slug: string) {
  return slug ? `/docs/${slug}` : "/docs";
}

export function twinPath(slug: string) {
  return `${pagePath(slug)}.md`;
}

export function findPage(pathname: string): DocsPageInfo | undefined {
  const path = pathname.replace(/\/+$/, "");
  const slug = path === "/docs" ? "" : path.replace(/^\/docs\//, "");
  return pages.find((page) => page.slug === slug);
}

function Nav({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <nav aria-label="Docs" className="flex flex-col gap-6">
      {groups.map((group) => (
        <section key={group.group}>
          <h2 className="font-mono text-xs font-bold tracking-wider text-quiet uppercase">
            {group.group}
          </h2>
          <ul className="mt-2 flex flex-col">
            {group.pages.map((page) => {
              const nested = group.pages.some(
                (parent) => parent.slug && page.slug.startsWith(`${parent.slug}/`),
              );
              return (
                <li key={page.slug}>
                  <NavLink
                    to={pagePath(page.slug)}
                    end
                    onClick={onNavigate}
                    className={({ isActive }) =>
                      `docs-nav-link block py-1 text-sm ${nested ? "pl-6" : "pl-3"} ${isActive ? "docs-nav-active font-semibold" : "text-quiet hover:text-body"}`
                    }
                  >
                    {page.nav ?? page.title}
                  </NavLink>
                </li>
              );
            })}
          </ul>
        </section>
      ))}
    </nav>
  );
}

function OnThisPage({ page }: { page: DocsPageInfo }) {
  if (page.headings.length === 0) return null;
  return (
    <nav aria-label="On this page">
      <h2 className="font-mono text-xs font-bold tracking-wider text-quiet uppercase">
        On this page
      </h2>
      <ul className="mt-3 flex flex-col gap-1.5 text-sm">
        {page.headings.map((heading) => (
          <li key={heading.id} className={heading.depth === 3 ? "pl-3" : undefined}>
            <a href={`#${heading.id}`} className="text-quiet hover:text-body">
              <BreakableWords text={heading.text} />
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}

function PrevNext({ page }: { page: DocsPageInfo }) {
  const at = pages.findIndex((p) => p.slug === page.slug);
  const prev = pages[at - 1];
  const next = pages[at + 1];
  return (
    <nav aria-label="Previous and next" className="mt-16 grid gap-4 pt-6 line-t sm:grid-cols-2">
      {prev ? (
        <Link to={pagePath(prev.slug)} className="docs-pager">
          <span className="font-mono text-xs text-quiet uppercase">
            <FontAwesomeIcon icon={faArrowLeft} /> Previous
          </span>
          <span className="font-semibold">{prev.nav ?? prev.title}</span>
        </Link>
      ) : (
        <span />
      )}
      {next && (
        <Link to={pagePath(next.slug)} className="docs-pager sm:items-end sm:text-right">
          <span className="font-mono text-xs text-quiet uppercase">
            Next <FontAwesomeIcon icon={faArrowRight} />
          </span>
          <span className="font-semibold">{next.nav ?? next.title}</span>
        </Link>
      )}
    </nav>
  );
}

export function DocsLayout() {
  const { pathname, hash } = useLocation();
  const page = findPage(pathname);
  const [menu, setMenu] = useState(false);
  const [searching, setSearching] = useState(false);
  const openSearch = useCallback(() => setSearching(true), []);

  useEffect(() => {
    if (hash) document.getElementById(decodeURIComponent(hash.slice(1)))?.scrollIntoView();
  }, [pathname, hash]);

  if (!page) return <Outlet />;
  return (
    <div className="docs-grid mx-auto w-full max-w-[96rem] px-5 sm:px-8">
      <aside className="docs-sidebar hidden lg:flex">
        <SearchButton onOpen={openSearch} />
        <div className="docs-sidebar-nav">
          <Nav />
        </div>
      </aside>
      <div className="min-w-0 pt-6 pb-16 lg:pt-10">
        <div className="mb-6 flex items-center gap-2 lg:hidden">
          <wa-button appearance="outlined" size="s" onClick={() => setMenu(true)}>
            <FontAwesomeIcon icon={faBars} slot="start" />
            Menu
          </wa-button>
          <div className="min-w-0 flex-1">
            <SearchButton onOpen={openSearch} />
          </div>
        </div>
        <SearchDialog open={searching} onOpen={openSearch} onClose={() => setSearching(false)} />
        <wa-drawer
          label="Docs"
          placement="start"
          open={menu}
          onwa-hide={(event: Event) => {
            if (event.target === event.currentTarget) setMenu(false);
          }}
        >
          <Nav onNavigate={() => setMenu(false)} />
        </wa-drawer>
        <header className="mb-8">
          <p className="font-mono text-xs font-bold tracking-wider text-brand-text uppercase">
            {page.group}
          </p>
          <h1 className="mt-2 text-3xl font-semibold text-balance wrap-anywhere sm:text-4xl">
            {page.title}
          </h1>
          <PageActions twin={twinPath(page.slug)} />
        </header>
        <article className="docs-prose">
          <Outlet />
        </article>
        <PrevNext page={page} />
      </div>
      <aside className="docs-toc hidden xl:block">
        <OnThisPage page={page} />
      </aside>
    </div>
  );
}
