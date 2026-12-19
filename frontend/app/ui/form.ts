import { useEffect, useRef, useState, type SyntheticEvent } from "react";

export function useSeed(open: boolean, key: unknown, seed: () => void): () => void {
  const [version, setVersion] = useState(0);
  const latest = useRef(seed);
  latest.current = seed;
  useEffect(() => {
    if (open) latest.current();
  }, [open, key, version]);
  return () => setVersion((current) => current + 1);
}

export function inputValue(event: SyntheticEvent | Event): string {
  return (event.target as HTMLInputElement).value;
}

export function inputChecked(event: SyntheticEvent | Event): boolean {
  return (event.target as HTMLInputElement).checked;
}

export function keptSecretHint(hint: string): string {
  return hint === ""
    ? "One is stored. Leave this blank to keep it."
    : `Stored: …${hint}. Leave this blank to keep it.`;
}

export function lines(text: string): string[] {
  return text
    .split(/[\n,]/)
    .map((line) => line.trim())
    .filter((line) => line !== "");
}
