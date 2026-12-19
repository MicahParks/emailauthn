import { pageFile, pagePath, readPages } from "./vite.mts";

type Entry = { path?: string; index?: boolean; file: string; children?: Entry[] };

export function docsRoutes(layout: string, dir: string): Entry {
  return {
    path: "docs",
    file: layout,
    children: readPages().flatMap((group) =>
      group.pages.map(({ slug }) => {
        const file = `${dir}/${pageFile(slug)}`;
        return slug ? { path: slug, file } : { index: true, file };
      }),
    ),
  };
}

export function docsPaths() {
  return readPages().flatMap((group) => group.pages.map(({ slug }) => pagePath(slug)));
}
