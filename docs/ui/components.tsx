import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/card/card.js";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faArrowRight } from "@fortawesome/sharp-regular-svg-icons/faArrowRight";
import { faCircleInfo } from "@fortawesome/sharp-regular-svg-icons/faCircleInfo";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import { Children, createContext, useContext, type ComponentProps, type ReactNode } from "react";
import { Link } from "react-router";

import { BreakableName, BreakableWords } from "./breakable";
import { CodeGroup, Pre } from "./code";

function isRoute(href: string) {
  return href.startsWith("/") && !href.startsWith("/api/") && !/\.[a-z0-9]+(?:[?#]|$)/i.test(href);
}

function A({ href = "", children, ...rest }: ComponentProps<"a">) {
  if (isRoute(href)) {
    return (
      <Link to={href} {...rest}>
        {children}
      </Link>
    );
  }
  return (
    <a href={href} {...rest}>
      {children}
    </a>
  );
}

const InTable = createContext(false);

function Table(props: ComponentProps<"table">) {
  return (
    <InTable value={true}>
      <div className="docs-table">
        <table {...props} />
      </div>
    </InTable>
  );
}

function Code({ children, ...rest }: ComponentProps<"code">) {
  const inTable = useContext(InTable);
  return (
    <code {...rest}>
      {inTable && typeof children === "string" ? <BreakableName text={children} /> : children}
    </code>
  );
}

function heading(Tag: "h2" | "h3" | "h4") {
  return function Heading({ children, ...rest }: ComponentProps<"h2">) {
    return (
      <Tag {...rest}>
        {Children.map(children, (child) =>
          typeof child === "string" ? <BreakableWords text={child} /> : child,
        )}
      </Tag>
    );
  };
}

function Note({ children }: { children: ReactNode }) {
  return (
    <wa-callout variant="brand" className="docs-callout">
      <FontAwesomeIcon icon={faCircleInfo} slot="icon" />
      <div>{children}</div>
    </wa-callout>
  );
}

function Warning({ children }: { children: ReactNode }) {
  return (
    <wa-callout variant="warning" className="docs-callout">
      <FontAwesomeIcon icon={faTriangleExclamation} slot="icon" />
      <div>{children}</div>
    </wa-callout>
  );
}

function Properties({ children }: { children: ReactNode }) {
  return <ul className="docs-properties not-prose">{children}</ul>;
}

function Property({ name, type, children }: { name: string; type?: string; children?: ReactNode }) {
  return (
    <li className="docs-property">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <code className="font-mono text-sm font-bold">{name}</code>
        {type && <span className="font-mono text-xs text-quiet">{type}</span>}
      </div>
      {children && <div className="docs-property-body">{children}</div>}
    </li>
  );
}

function Row({ children }: { children: ReactNode }) {
  return <div className="docs-row">{children}</div>;
}

function Col({ sticky = false, children }: { sticky?: boolean; children: ReactNode }) {
  return <div className={sticky ? "docs-col docs-col-sticky" : "docs-col"}>{children}</div>;
}

function Button({
  href,
  variant = "brand",
  arrow,
  children,
}: {
  href: string;
  variant?: "brand" | "outline";
  arrow?: "right";
  children: ReactNode;
}) {
  return (
    <Link to={href} className={variant === "brand" ? "button button-brand" : "button"}>
      {children}
      {arrow && <FontAwesomeIcon icon={faArrowRight} />}
    </Link>
  );
}

function Screenshot({
  light,
  dark,
  alt,
  width,
  height,
}: {
  light: string;
  dark?: string;
  alt: string;
  width: string;
  height: string;
}) {
  const image = (src: string, scheme?: string) => (
    <img
      src={src}
      alt={alt}
      width={width}
      height={height}
      loading="lazy"
      decoding="async"
      className={scheme && `docs-screenshot-${scheme}`}
    />
  );
  return (
    <figure className="docs-screenshot not-prose">
      {image(light, dark && "light")}
      {dark && image(dark, "dark")}
    </figure>
  );
}

function Cards({ children }: { children: ReactNode }) {
  return <div className="not-prose my-6 grid gap-4 sm:grid-cols-2">{children}</div>;
}

function Card({ href, title, children }: { href: string; title: string; children: ReactNode }) {
  return (
    <wa-card className="docs-card">
      <h3 className="text-base font-semibold">
        <Link to={href} className="docs-card-link">
          {title}
        </Link>
      </h3>
      <div className="mt-1 text-sm text-quiet">{children}</div>
    </wa-card>
  );
}

const COMPONENTS = {
  a: A,
  code: Code,
  h2: heading("h2"),
  h3: heading("h3"),
  h4: heading("h4"),
  pre: Pre,
  table: Table,
  Note,
  Warning,
  Properties,
  Property,
  Row,
  Col,
  CodeGroup,
  Button,
  Screenshot,
  Cards,
  Card,
};

export function useMDXComponents() {
  return COMPONENTS;
}
