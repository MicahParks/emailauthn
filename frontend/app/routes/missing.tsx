import { Link } from "react-router";

export function meta() {
  return [{ title: "Page not found" }, { name: "robots", content: "noindex" }];
}

export default function Missing() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col items-start justify-center gap-4 p-6">
      <h1 className="text-2xl font-semibold">This page does not exist</h1>
      <p className="text-quiet">The link may be old, or the page may have moved.</p>
      <Link className="font-medium text-brand-text underline" to="/">
        Go to the start
      </Link>
    </main>
  );
}
