export type Child = Node | string | null | undefined | false;
type Attributes = Record<string, string | number | boolean | null | undefined | ((event: never) => void)>;

/** Creates an element: a function value is a listener for the event its `on…` name gives, `true` an empty attribute. */
export function h<Tag extends keyof HTMLElementTagNameMap>(
  tag: Tag,
  attributes: Attributes = {},
  ...children: Child[]
): HTMLElementTagNameMap[Tag] {
  const element = document.createElement(tag);
  for (const [name, value] of Object.entries(attributes)) {
    if (typeof value === "function") element.addEventListener(name.slice(2), value as EventListener);
    else if (value === true) element.setAttribute(name, "");
    else if (value !== false && value !== null && value !== undefined) element.setAttribute(name, String(value));
  }
  element.append(
    ...children.filter((child): child is Node | string => typeof child === "string" || child instanceof Node),
  );
  return element;
}

/** Creates an SVG element with its attributes and children. */
export function svg<Tag extends keyof SVGElementTagNameMap>(
  tag: Tag,
  attributes: Record<string, string>,
  ...children: SVGElement[]
): SVGElementTagNameMap[Tag] {
  const element = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [name, value] of Object.entries(attributes)) element.setAttribute(name, value);
  element.append(...children);
  return element;
}

export function clock(ms: number, locale: string): string {
  return new Intl.DateTimeFormat(locale, { timeStyle: "short" }).format(ms);
}

export function day(ms: number, locale: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: "medium" }).format(ms);
}

/** A browser and system out of a user agent, such as "Chrome · Windows"; "" when it names neither. */
export function device(userAgent: string): string {
  const pick = (names: Record<string, RegExp>) =>
    Object.entries(names).find(([, pattern]) => pattern.test(userAgent))?.[0];
  const browser = pick({ Edge: /Edg\//, Opera: /OPR\//, Firefox: /Firefox\//, Chrome: /Chrome\//, Safari: /Safari\// });
  const system = pick({
    Windows: /Windows/,
    Android: /Android/,
    iOS: /iPhone|iPad/,
    macOS: /Macintosh/,
    ChromeOS: /CrOS/,
    Linux: /Linux/,
  });
  return [browser, system].filter(Boolean).join(" · ");
}

/** A QR code as a picture: dark modules on white whatever the color scheme, with the quiet zone a scanner needs. */
export function qrImage(modules: readonly (readonly boolean[])[], label: string): SVGSVGElement {
  const quiet = 4;
  const size = String(modules.length + quiet * 2);
  const ink = modules.flatMap((row, y) => row.map((dark, x) => (dark ? `M${x + quiet} ${y + quiet}h1v1h-1z` : "")));
  return svg(
    "svg",
    { class: "qr", part: "qr", viewBox: `0 0 ${size} ${size}`, role: "img", "aria-label": label },
    svg("rect", { width: size, height: size, fill: "#fff" }),
    svg("path", { fill: "#000", "shape-rendering": "crispEdges", d: ink.join("") }),
  );
}

/** Whether a URL is one a page may be sent to: http or https, relative ones included. */
export function navigable(url: string): boolean {
  try {
    return /^https?:$/.test(new URL(url, location.href).protocol);
  } catch {
    return false;
  }
}
