import type { ReactNode, TdHTMLAttributes, ThHTMLAttributes } from "react";

export function Table({ children, label }: { children: ReactNode; label: string }) {
  return (
    <div className="relative overflow-x-auto">
      <table aria-label={label} className="w-full min-w-[36rem] border-collapse text-left text-sm">
        {children}
      </table>
    </div>
  );
}

export function Th({ className = "", ...props }: ThHTMLAttributes<HTMLTableCellElement>) {
  return (
    <th
      scope="col"
      className={`border-b border-line bg-lowered px-5 py-2.5 text-xs font-medium tracking-wide whitespace-nowrap text-quiet uppercase ${className}`}
      {...props}
    />
  );
}

export function ThActions() {
  return (
    <Th className="text-right">
      <span className="sr-only">Actions</span>
    </Th>
  );
}

export function Td({ className = "", ...props }: TdHTMLAttributes<HTMLTableCellElement>) {
  return <td className={`border-b border-line px-5 py-3 align-middle ${className}`} {...props} />;
}

export function Row({ children, onClick }: { children: ReactNode; onClick?: () => void }) {
  return (
    <tr
      onClick={onClick}
      className={`last:[&>td]:border-b-0 ${onClick ? "cursor-pointer transition-colors hover:bg-lowered" : ""}`}
    >
      {children}
    </tr>
  );
}
