import { useIsFetching } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useNavigation } from "react-router";

const PATIENCE_MS = 120;

export function RouteProgress() {
  const navigating = useNavigation().state !== "idle";
  const reading = useIsFetching({ predicate: (query) => query.state.data === undefined }) > 0;
  const busy = navigating || reading;
  const [shown, setShown] = useState(false);
  useEffect(() => {
    if (!busy) {
      setShown(false);
      return;
    }
    const timer = setTimeout(() => setShown(true), PATIENCE_MS);
    return () => clearTimeout(timer);
  }, [busy]);
  if (!shown) return null;
  return (
    <div className="pointer-events-none sticky top-0 z-30 h-0">
      <div className="busy-bar" role="progressbar" aria-label="Loading" />
    </div>
  );
}
