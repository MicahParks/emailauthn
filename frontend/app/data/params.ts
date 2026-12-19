import { useSearchParams } from "react-router";

export function useFilters() {
  const [params, setParams] = useSearchParams();
  return {
    get: (key: string) => params.get(key) ?? "",
    set: (changes: Record<string, string>) =>
      setParams(
        (current) => {
          const next = new URLSearchParams(current);
          for (const [key, value] of Object.entries(changes)) {
            if (value) next.set(key, value);
            else next.delete(key);
          }
          return next;
        },
        { replace: true, preventScrollReset: true },
      ),
    clear: () => setParams({}, { replace: true, preventScrollReset: true }),
  };
}

export function listParam(value: string): string[] {
  return value.split(",").filter(Boolean);
}

export function selectedList(event: { target: EventTarget | null }): string[] {
  const value = (event.target as { value?: string | string[] } | null)?.value ?? "";
  return (Array.isArray(value) ? value : [value]).filter(Boolean);
}

export function selectedValues(event: { target: EventTarget | null }): string {
  return selectedList(event).join(",");
}
