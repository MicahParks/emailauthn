declare module "virtual:docs/pages" {
  export const groups: {
    group: string;
    pages: {
      slug: string;
      title: string;
      description: string;
      nav?: string;
      headings: { depth: 2 | 3; id: string; text: string }[];
    }[];
  }[];
}

declare module "virtual:docs/search" {
  export const sections: {
    id: string;
    slug: string;
    page: string;
    heading: string;
    anchor: string;
    text: string;
  }[];
}
