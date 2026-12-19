import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/file-input/file-input.js";
import type WaFileInput from "@awesome.me/webawesome-pro/dist/components/file-input/file-input.js";
import { useState, type ReactNode } from "react";
import { errorMessage } from "~/api/transport";

export const kilobytes = (bytes: number | bigint) =>
  Math.ceil(Number(bytes) / 1024).toLocaleString();

export function LogoField({
  uri,
  alt,
  empty,
  swatch,
  accept,
  own,
  editable,
  maxBytes,
  tooBig,
  uploading,
  error,
  onUpload,
  onRemove,
  children,
}: {
  uri: string;
  alt: string;
  empty: ReactNode;
  swatch: string;
  accept: string;
  own: boolean;
  editable: boolean;
  maxBytes: number | bigint;
  tooBig: (size: string, most: string) => string;
  uploading: boolean;
  error: unknown;
  onUpload: (content: Uint8Array<ArrayBuffer>, contentType: string) => void;
  onRemove: () => void;
  children?: ReactNode;
}) {
  const [refused, setRefused] = useState("");
  const problem = refused || (error ? errorMessage(error) : "");
  const choose = async (event: Event) => {
    const input = event.target as WaFileInput;
    const file = input.files[0];
    if (!file) return;
    input.files = [];
    if (file.size > maxBytes) {
      setRefused(tooBig(kilobytes(file.size), kilobytes(maxBytes)));
      return;
    }
    setRefused("");
    onUpload(new Uint8Array(await file.arrayBuffer()), file.type);
  };

  return (
    <>
      <div className={`flex h-24 items-center justify-center p-4 line ${swatch}`}>
        {uri === "" ? (
          empty
        ) : (
          <img src={uri} alt={alt} className="max-h-12 max-w-full object-contain" />
        )}
      </div>
      {children}
      {editable && (
        <>
          <wa-file-input
            size="s"
            label={own ? "Replace it" : "Upload one"}
            accept={accept}
            disabled={uploading}
            onChange={choose}
          />
          {own && (
            <div>
              <wa-button size="s" variant="danger" appearance="outlined" onClick={onRemove}>
                Remove
              </wa-button>
            </div>
          )}
        </>
      )}
      {problem && (
        <wa-callout variant="danger" size="s">
          {problem}
        </wa-callout>
      )}
    </>
  );
}
