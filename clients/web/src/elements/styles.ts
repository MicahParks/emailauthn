type Palette = Record<string, readonly [light: string, dark: string]>;

const colors: Palette = {
  surface: ["#fff", "#18181b"],
  page: ["#f4f4f5", "#09090b"],
  text: ["#18181b", "#fafafa"],
  "text-quiet": ["#52525b", "#a1a1aa"],
  border: ["#e4e4e7", "#3f3f46"],
  input: ["#fff", "#09090b"],
  "input-border": ["#71717a", "#8e8e98"],
  brand: ["#18181b", "#fafafa"],
  "on-brand": ["#fff", "#18181b"],
  danger: ["#b91c1c", "#fca5a5"],
  "danger-surface": ["#fef2f2", "#2c1114"],
  success: ["#166534", "#86efac"],
  "success-surface": ["#f0fdf4", "#0f2417"],
};

const shadows = [
  "0 1px 2px rgb(0 0 0/.06),0 12px 32px -12px rgb(0 0 0/.16)",
  "0 1px 2px rgb(0 0 0/.5),0 12px 32px -12px rgb(0 0 0/.7)",
] as const;

function palette(scheme: 0 | 1): string {
  const declarations = Object.entries(colors).map(([name, values]) => {
    const fallback =
      name === "brand" || name === "on-brand" ? `var(--_config-${name},${values[scheme]})` : values[scheme];
    return `--_${name}:var(--ea-color-${name},${fallback})`;
  });
  const logos = scheme === 0 ? "--_logo-light:block;--_logo-dark:none" : "--_logo-light:none;--_logo-dark:block";
  return `${declarations.join(";")};--_shadow:var(--ea-shadow,${shadows[scheme]});${logos};color-scheme:${scheme === 0 ? "light" : "dark"}`;
}

export const styles = `
:host{${palette(0)};--_focus:var(--ea-color-focus,var(--_brand));--_radius:var(--ea-radius,.5em);--_line:var(--ea-border-width,1px);display:block;box-sizing:border-box;font-family:var(--ea-font-family,inherit);font-size:var(--ea-font-size,1rem);line-height:1.5;color:var(--_text);text-align:start;-webkit-text-size-adjust:100%}
@media (prefers-color-scheme:dark){:host(:not([color-scheme=light])){${palette(1)}}}
:host([color-scheme=dark]){${palette(1)}}
:host([hidden]){display:none}
*,*::before,*::after{box-sizing:border-box}
[hidden]{display:none!important}
.frame{container-type:inline-size}
:host([layout=page]) .frame{display:grid;place-items:center;min-block-size:100dvh;padding:2.5em 1em;background:var(--_page)}
.card{inline-size:100%;max-inline-size:var(--ea-width,25em);margin-inline:auto;padding:var(--ea-padding,2em);background:var(--_surface);border:var(--_line) solid var(--_border);border-radius:calc(var(--_radius)*1.5);box-shadow:var(--_shadow)}
:host([layout=bare]) .card{max-inline-size:none;padding:0;background:none;border:0;border-radius:0;box-shadow:none}
.brand{margin-block-end:1.5em}
.logo{max-block-size:3em;max-inline-size:12em;object-fit:contain}
.logo.light{display:var(--_logo-light)}
.logo.dark{display:var(--_logo-dark)}
.brand-icon{display:block;inline-size:3em;block-size:3em;object-fit:contain}
.swap .brand-icon{display:none}
@container (max-width:24em){.card{padding:var(--ea-padding,1.25em)}.swap .brand-icon{display:block}.swap .logo{display:none}}
.step,form{display:flex;flex-direction:column;gap:1em}
h1,h2,h3,p{margin:0}
.title{font-size:1.375em;font-weight:600;line-height:1.25;text-wrap:balance;outline:0}
.text{font-size:.9375em;text-wrap:pretty}
.quiet{color:var(--_text-quiet)}
.small{font-size:.875em}
h1,h2,h3{overflow-wrap:anywhere}
strong{font-weight:600;overflow-wrap:anywhere}
.field{display:flex;flex-direction:column;gap:.375em}
label{font-size:.875em;font-weight:500}
input{font:inherit;color:inherit}
.input{inline-size:100%;block-size:2.75em;padding:0 .75em;font-size:max(1em,16px);background:var(--_input);border:var(--_line) solid var(--_input-border);border-radius:var(--_radius);outline:0}
.input:focus-visible,.button:focus-visible,.trigger:focus-visible,.item:focus-visible,.dialog:focus-visible,slot[name=menu]::slotted(:focus-visible){outline:2px solid var(--_focus);outline-offset:2px}
.input[aria-invalid=true],.code[data-invalid] .slot{border-color:var(--_danger)}
.button{display:inline-flex;align-items:center;justify-content:center;gap:.5em;font:inherit;cursor:pointer;border-radius:var(--_radius);border:var(--_line) solid transparent;margin:0}
.button.primary{inline-size:100%;min-block-size:2.75em;padding:.5em 1em;font-weight:600;color:var(--_on-brand);background:var(--_brand)}
.button.primary:hover{opacity:.9}
.button.primary:active{opacity:.8}
.button.outline{min-block-size:2.5em;padding:.375em 1em;font-weight:500;color:inherit;background:none;border-color:var(--_input-border)}
.button.outline:hover{background:color-mix(in srgb,currentColor 8%,transparent)}
.button.link{min-block-size:1.75em;padding:0 .125em;font-size:.875em;font-weight:500;color:inherit;background:none;text-decoration:underline;text-underline-offset:.2em}
.button.link:hover{text-decoration-thickness:2px}
.button:disabled,.button[aria-disabled=true]{cursor:not-allowed;opacity:.55}
.button.link[aria-disabled=true]{text-decoration:none}
.button.countdown{font-variant-numeric:tabular-nums}
.button[data-busy]{cursor:progress}
.row{display:flex;flex-wrap:wrap;justify-content:space-between;gap:.25em 1em}
.spinner{flex:none;inline-size:1em;block-size:1em;border:2px solid currentColor;border-inline-end-color:transparent;border-radius:50%;animation:spin .7s linear infinite}
@keyframes spin{to{transform:rotate(1turn)}}
@media (prefers-reduced-motion:reduce){.spinner{animation-duration:2.8s}.caret{animation:none!important}}
.working{display:flex;align-items:center;gap:.75em}
.message{padding:.625em .875em;font-size:.875em;border-radius:var(--_radius);border:var(--_line) solid}
.message.danger{color:var(--_danger);background:var(--_danger-surface)}
.message.success{color:var(--_success);background:var(--_success-surface)}
.icon,.mark{flex:none;inline-size:1.25em;block-size:1.125em;overflow:visible}
:is(.step,form)>.icon{align-self:start;inline-size:auto;block-size:1.5em;color:var(--_text-quiet)}
.code{position:relative}
.slots{display:grid;grid-template-columns:repeat(var(--_n),minmax(0,3em));gap:clamp(.25em,2cqi,.5em);justify-content:space-between}
.slot{display:flex;align-items:center;justify-content:center;block-size:3em;font-size:1.25em;font-weight:600;font-variant-numeric:tabular-nums;background:var(--_input);border:var(--_line) solid var(--_input-border);border-radius:var(--_radius)}
.code:focus-within .slot[data-active]{outline:2px solid var(--_focus);outline-offset:2px}
.caret{inline-size:2px;block-size:1.25em;background:currentColor;animation:blink 1.1s steps(1) infinite}
@keyframes blink{50%{opacity:0}}
.code:not(:focus-within) .caret{display:none}
.code input{position:absolute;inset:0;inline-size:100%;block-size:100%;padding:0;font-size:max(1em,16px);color:transparent;caret-color:transparent;background:none;border:0;outline:0;cursor:text}
.code input::selection{background:transparent}
.facts{display:flex;flex-direction:column;gap:.125em;margin:0;padding:.75em .875em;list-style:none;font-size:.875em;overflow-wrap:anywhere;border:var(--_line) solid var(--_border);border-radius:var(--_radius)}
.facts li:first-child{font-weight:600}
.buttons{display:flex;flex-wrap:wrap;gap:.75em}
.buttons .button{flex:1 1 8em;min-block-size:2.75em}
.captcha:not([hidden]){min-block-size:4em}
.links{display:flex;flex-wrap:wrap;gap:.25em 1em}
.links a{color:inherit;text-underline-offset:.2em}
.links a:focus-visible{outline:2px solid var(--_focus);outline-offset:2px;border-radius:2px}
footer{margin-block-start:1.5em;font-size:.875em;color:var(--_text-quiet)}
.anchor{position:relative;display:inline-block}
:host(emailauthn-user-button){display:inline-block}
.trigger{display:inline-flex;align-items:center;gap:.5em;max-inline-size:100%;padding:.125em;font:inherit;color:inherit;background:none;border:0;border-radius:999px;cursor:pointer}
.trigger.labelled{padding-inline-end:.625em}
.trigger .icon{inline-size:auto;block-size:.75em}
.avatar{display:inline-flex;flex:none;align-items:center;justify-content:center;inline-size:2.25em;block-size:2.25em;font-weight:600;line-height:1;color:var(--_on-brand);background:var(--_brand);border-radius:50%;text-transform:uppercase}
.avatar::before{content:attr(data-initial)}
.avatar.placeholder{background:var(--_border)}
.ellipsis{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.popover{position:absolute;z-index:var(--ea-z-index,1000);inset-block-start:calc(100% + .375em);inset-inline-end:0;min-inline-size:14em;max-inline-size:min(20em,calc(100vw - 1em));padding:.375em;background:var(--_surface);border:var(--_line) solid var(--_border);border-radius:calc(var(--_radius)*1.5);box-shadow:var(--_shadow)}
:host([placement$=start]) .popover{inset-inline:0 auto}
:host([placement^=top]) .popover{inset-block:auto calc(100% + .375em)}
.popover-header{padding:.5em .625em;font-size:.875em;border-block-end:var(--_line) solid var(--_border);margin-block-end:.375em}
[role=menu]{display:flex;flex-direction:column}
.item,slot[name=menu]::slotted(*){display:flex;align-items:center;gap:.625em;inline-size:100%;min-block-size:2.5em;padding:.375em .625em;font:inherit;font-size:.9375em;color:inherit;text-align:start;text-decoration:none;background:none;border:0;border-radius:var(--_radius);cursor:pointer}
.item:hover,.item:focus-visible,slot[name=menu]::slotted(:hover),slot[name=menu]::slotted(:focus-visible){background:color-mix(in srgb,currentColor 8%,transparent)}
.item .icon{block-size:1em}
.sections{display:flex;flex-direction:column;gap:1.5em}
section{display:flex;flex-direction:column;gap:.5em;padding-block-start:1.25em;border-block-start:var(--_line) solid var(--_border)}
section h3{font-size:.875em;font-weight:600;color:var(--_text-quiet)}
.split{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:.5em 1em}
.badge{flex:none;padding:.125em .5em;font-size:.75em;font-weight:600;color:var(--_success);background:var(--_success-surface);border:var(--_line) solid;border-radius:999px}
.badge.plain{color:var(--_text-quiet);background:none}
section h3{outline:0}
.list{display:flex;flex-direction:column;margin:0;padding:0;list-style:none}
.entry{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:.25em 1em;padding-block:.625em}
.entry+.entry{border-block-start:var(--_line) solid var(--_border)}
.about{display:flex;flex:1 1 12em;flex-direction:column;gap:.125em;min-inline-size:0}
.named{display:flex;flex-wrap:wrap;align-items:center;gap:.375em .5em;min-inline-size:0;font-size:.9375em}
.row.start{justify-content:flex-start;align-items:center}
.entry.stacked>.about,.entry.stacked>.row{flex-basis:100%}
.entry.stacked>.row{justify-content:flex-start}
.row:has(>.asking)>:not(.asking){display:none}
.row>.asking.step{flex:1 1 100%;padding-block-start:.5em}
.tail:empty{margin-block-start:-1em}
.button.wide{inline-size:100%;min-block-size:2.75em}
.button.fit{inline-size:auto}
.button.link.danger{color:var(--_danger)}
a.button{text-decoration:none}
.button.way{position:relative;padding-inline:2.75em}
.button.way>.mark,.button.way>.icon{position:absolute;inset-inline-start:1em}
.divider{display:flex;align-items:center;gap:.75em;font-size:.8125em;color:var(--_text-quiet)}
.divider::before,.divider::after{content:"";flex:1;border-block-start:var(--_line) solid var(--_border)}
.revealed{position:relative}
.revealed .input{padding-inline-end:2.75em}
.reveal{position:absolute;inset-block:0;inset-inline-end:0;display:flex;align-items:center;justify-content:center;inline-size:2.75em;padding:0;color:var(--_text-quiet);background:none;border:0;border-radius:var(--_radius);cursor:pointer}
.reveal:focus-visible{outline:2px solid var(--_focus);outline-offset:-3px}
.unseen{position:absolute;inline-size:1px;block-size:1px;margin:-1px;padding:0;overflow:hidden;clip-path:inset(50%);border:0;opacity:0;pointer-events:none}
.qr{align-self:center;inline-size:min(100%,11em);block-size:auto;border:var(--_line) solid var(--_border);border-radius:var(--_radius)}
.label{font-size:.875em;font-weight:500}
.key,.codes,.code-text{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
.key{font-size:.9375em;overflow-wrap:anywhere}
.codes{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,20ch),1fr));gap:.375em 1em;margin:0;padding:.875em 1em;list-style:none;font-size:.875em;font-variant-numeric:tabular-nums;white-space:nowrap;border:var(--_line) solid var(--_border);border-radius:var(--_radius)}
.dialog{inline-size:min(100vw - 2em,27em);max-block-size:calc(100dvh - 2em);padding:0;overflow:auto;color:var(--_text);background:none;border:0;border-radius:calc(var(--_radius)*1.5)}
.dialog::backdrop{background:rgb(0 0 0/.55)}
.sheet{display:flex;flex-direction:column;gap:1em;padding:var(--ea-padding,2em);background:var(--_surface);border:var(--_line) solid var(--_border);border-radius:calc(var(--_radius)*1.5);box-shadow:var(--_shadow)}
@media (max-width:26em){.sheet{padding:var(--ea-padding,1.25em)}}
@media (forced-colors:active){.button.primary,.avatar,.sheet{border:1px solid ButtonText}.slot[data-active]{outline:2px solid Highlight}}
`;

const sheets = new WeakMap<Document, CSSStyleSheet>();

export function adoptStyles(root: ShadowRoot): void {
  const document = root.ownerDocument;
  let sheet = sheets.get(document);
  if (!sheet) {
    sheet = new (document.defaultView ?? window).CSSStyleSheet();
    sheet.replaceSync(styles);
    sheets.set(document, sheet);
  }
  root.adoptedStyleSheets = [sheet];
}

const hex = /^#[0-9a-f]{6}$/i;

/** The project's brand colors, as defaults that `--ea-color-brand` and `--ea-color-on-brand` still override. */
export function brandSheet(root: ShadowRoot, color: string, textColor: string): void {
  const [base] = root.adoptedStyleSheets;
  if (!base) return;
  if (!hex.test(color) || !hex.test(textColor)) {
    root.adoptedStyleSheets = [base];
    return;
  }
  const sheet = new (root.ownerDocument.defaultView ?? window).CSSStyleSheet();
  sheet.replaceSync(`:host{--_config-brand:${color};--_config-on-brand:${textColor}}`);
  root.adoptedStyleSheets = [base, sheet];
}
