import { useState } from "react";
import { toast } from "./toast";

export function download(filename: string, content: BlobPart | BlobPart[], type: string): void {
  const url = URL.createObjectURL(new Blob(Array.isArray(content) ? content : [content], { type }));
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.append(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

type ExportPage = { content: Uint8Array; nextPageToken: string };

export function usePagedExport() {
  const [pending, setPending] = useState(false);
  const run = async (
    file: { name: string; type: string; done: string },
    page: (pageToken: string) => Promise<ExportPage>,
  ) => {
    setPending(true);
    try {
      const parts: Uint8Array<ArrayBuffer>[] = [];
      let pageToken = "";
      do {
        const next = await page(pageToken);
        parts.push(new Uint8Array(next.content));
        pageToken = next.nextPageToken;
      } while (pageToken !== "");
      download(file.name, parts, file.type);
      toast.success(file.done);
    } catch (error) {
      toast.error(error);
    } finally {
      setPending(false);
    }
  };
  return { pending, run };
}
