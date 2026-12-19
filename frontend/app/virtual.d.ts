declare module "virtual:licenses" {
  export type MdNode = {
    type: string;
    value?: string;
    depth?: number;
    ordered?: boolean;
    children?: MdNode[];
  };
  const texts: Record<string, MdNode>;
  export default texts;
}
