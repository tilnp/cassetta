import { useEffect, type ReactNode } from "react";

interface Props {
  title: string;
  actions?: ReactNode;
  children?: ReactNode;
}

// Page is a view's top: its one h1, also the document title, so a screen reader announces where a link went.
export function Page({ title, actions, children }: Props) {
  useEffect(() => {
    document.title = `${title} · Cassetta`;
  }, [title]);
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        {actions}
      </div>
      {children}
    </div>
  );
}
