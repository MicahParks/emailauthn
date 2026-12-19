import { useEffect, useState } from "react";

export type FollowEtag = (from: string, to: string) => void;

export function editsAfter<T extends object>(edits: T, sent: object): T {
  return Object.fromEntries(
    Object.entries(edits).filter(
      ([key, value]) => value !== (sent as Record<string, unknown>)[key],
    ),
  ) as T;
}

export function usePinnedEtag(dirty: boolean, savedEtag: string) {
  const [pinned, setPinned] = useState(savedEtag);
  useEffect(() => {
    if (!dirty) setPinned(savedEtag);
  }, [dirty, savedEtag]);
  const follow: FollowEtag = (from, to) =>
    setPinned((current) => (current === from ? to : current));
  return { etag: dirty ? pinned : savedEtag, follow };
}

export function useDraft<T extends object>(saved: T, savedEtag = "") {
  const [edits, setEdits] = useState<Partial<T>>({});
  const changed = (Object.keys(edits) as (keyof T & string)[]).filter(
    (key) => edits[key] !== saved[key],
  );
  const dirty = changed.length > 0;
  const pin = usePinnedEtag(dirty, savedEtag);
  return {
    value: { ...saved, ...edits } as T,
    paths: changed.map((key) => key.replace(/[A-Z]/g, (letter) => `_${letter.toLowerCase()}`)),
    dirty,
    etag: pin.etag,
    set: (patch: Partial<T>) => setEdits((current) => ({ ...current, ...patch })),
    follow: pin.follow,
    settle: (sent: Partial<T>) => setEdits((current) => editsAfter(current, sent)),
    reset: () => setEdits({}),
  };
}

export type Draft<T extends object> = ReturnType<typeof useDraft<T>>;

export function useDebounced(value: string, delay: number): string {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}
