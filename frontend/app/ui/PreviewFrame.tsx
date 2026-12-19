import { useEffect, useState } from "react";

export function inertEmail(html: string): string {
  return html
    .replace(/<link\b[^>]*\/\/fonts\.(?:googleapis|gstatic)\.com[^>]*>/gi, "")
    .replace(/<head\b[^>]*>/i, '$&<base target="_blank">');
}

export function PreviewFrame({
  title,
  html,
  width,
  height,
}: {
  title: string;
  html: string;
  width: number;
  height: number;
}) {
  const [box, setBox] = useState<HTMLDivElement | null>(null);
  const [available, setAvailable] = useState(0);
  useEffect(() => {
    if (!box) return;
    const observer = new ResizeObserver(([entry]) => setAvailable(entry.contentRect.width));
    observer.observe(box);
    return () => observer.disconnect();
  }, [box]);
  const scale = available > 0 ? Math.min(1, available / width) : 1;
  return (
    <div ref={setBox} className="overflow-hidden bg-lowered">
      <div className="mx-auto" style={{ width: width * scale, height: height * scale }}>
        <iframe
          sandbox=""
          srcDoc={inertEmail(html)}
          title={title}
          className="origin-top-left"
          style={{ width, height, transform: `scale(${scale})` }}
        />
      </div>
    </div>
  );
}
