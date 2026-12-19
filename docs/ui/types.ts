import type { groups } from "virtual:docs/pages";
import type { sections } from "virtual:docs/search";

type PageWithHeadings = (typeof groups)[number]["pages"][number];

export type Heading = PageWithHeadings["headings"][number];
export type DocsPage = Omit<PageWithHeadings, "headings">;
export type DocsGroup = { group: string; pages: DocsPage[] };
export type Section = (typeof sections)[number];
