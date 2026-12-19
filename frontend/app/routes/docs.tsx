import { DocsLayout, findPage } from "../../../docs/ui/layout";
import { SitePage, siteLinks } from "~/ui/SitePage";
import type { Route } from "./+types/docs";

export const links = siteLinks;

export function meta({ location }: Route.MetaArgs) {
  const page = findPage(location.pathname);
  if (!page) return [{ title: "This page does not exist — EmailAuthn docs" }];
  const title = page.slug ? `${page.title} — EmailAuthn docs` : "EmailAuthn docs";
  return [
    { title },
    { name: "description", content: page.description },
    { name: "robots", content: "noindex" },
  ];
}

export default function Docs() {
  return (
    <SitePage>
      <DocsLayout />
    </SitePage>
  );
}
