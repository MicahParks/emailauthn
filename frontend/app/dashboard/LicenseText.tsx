import "@awesome.me/webawesome-pro/dist/components/details/details.js";
import { Fragment, type ReactNode } from "react";
import texts, { type MdNode } from "virtual:licenses";
import { Code } from "~/ui/Code";

function render(node: MdNode, key: number): ReactNode {
  const children = node.children?.map(render);
  switch (node.type) {
    case "heading":
      return node.depth === 1 ? null : (
        <h3 key={key} className="mt-5 mb-2 text-base font-semibold">
          {children}
        </h3>
      );
    case "paragraph":
      return (
        <p key={key} className="mb-3">
          {children}
        </p>
      );
    case "text":
      return node.value;
    case "strong":
      return <strong key={key}>{children}</strong>;
    case "emphasis":
      return <em key={key}>{children}</em>;
    case "inlineCode":
      return <Code key={key}>{node.value}</Code>;
    case "list": {
      const List = node.ordered ? "ol" : "ul";
      return (
        <List key={key} className={`mb-3 pl-5 ${node.ordered ? "list-decimal" : "list-disc"}`}>
          {children}
        </List>
      );
    }
    case "listItem":
      return (
        <li key={key} className="mb-1">
          {node.children?.map((child, index) =>
            child.type === "paragraph" ? child.children?.map(render) : render(child, index),
          )}
        </li>
      );
    case "blockquote":
      return (
        <blockquote key={key} className="mb-3 well px-3 pt-3">
          {children}
        </blockquote>
      );
    default:
      return <Fragment key={key}>{children}</Fragment>;
  }
}

function LicenseText({ id }: { id: string }) {
  const text = texts[id];
  return text ? <div className="max-w-prose text-sm text-pretty">{render(text, 0)}</div> : null;
}

export function ReadLicense({
  name,
  id,
  className,
}: {
  name: string;
  id: string;
  className?: string;
}) {
  return (
    <wa-details summary={`Read the ${name}`} appearance="plain" className={className}>
      <LicenseText id={id} />
    </wa-details>
  );
}
