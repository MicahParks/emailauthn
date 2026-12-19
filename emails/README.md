# Emails

Maizzle 6 sources for the transactional emails. `npm run build` renders `templates/*.vue` to Go `text/template` files in `../internal/emailtmpl/templates/`; commit the output.

Dynamic values are written with `v('Field')` from `go.ts` (`{{ html .Field }}`), `<If field="…">`, and `<Each field="…">` (`{{ range .Field }}`, inside which `v` reads the item's fields). The brand colors are the sentinels `#fe0001` and `#fe0002` in `components/Shell.vue`, swapped for `{{ .BrandColor }}` and `{{ .BrandTextColor }}` after the build.

`npm run preview` fills the built templates with sample data and writes static pages to `build/preview/`: the presets `--purpose` has, the notice, and the security notice `--notice` names (`--locale`, `--purpose`, `--notice`, `--code`, `--brand`, `--minutes`).

Every component used here is Maizzle's own (`@maizzle/framework`, MIT) or written in this directory. The document head in `components/Shell.vue` follows Maizzle's `Layout` component.
