import { useEffect, type ReactNode } from "react";
import { Link } from "react-router";

import { CassetteIcon, ChevronLeftIcon } from "./icons";

interface Props {
  title: string;
  actions?: ReactNode;
  // back links a page that lives under another (docs/design.md: Import under Settings → Data).
  back?: { to: string; label: string };
  // narrow centres a single short task (sign-in, setup) under the brand mark.
  narrow?: boolean;
  children?: ReactNode;
}

// Page is a view's top: its one h1, also the document title, so a screen reader announces where a link went.
export function Page({ title, actions, back, narrow = false, children }: Props) {
  useEffect(() => {
    document.title = `${title} · Cassetta`;
  }, [title]);
  if (narrow) {
    return (
      <div className="mx-auto flex w-full max-w-100 flex-col gap-6 pt-4 md:pt-12">
        <div className="flex flex-col items-center gap-3 text-center">
          <CassetteIcon size={40} className="text-accent" />
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        </div>
        {children}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        {back && (
          <Link
            to={back.to}
            className="text-muted hover:text-fg -ml-1 flex w-fit items-center gap-1 rounded-md px-1 text-[13px] font-medium"
          >
            <ChevronLeftIcon size={16} />
            {back.label}
          </Link>
        )}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          {actions}
        </div>
      </div>
      {children}
    </div>
  );
}
