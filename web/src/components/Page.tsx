import { useEffect, type ReactNode } from "react";
import { Link } from "react-router";

import { CassetteIcon, ChevronLeftIcon } from "./icons";

interface Props {
  title: string;
  // documentTitle names the page in the document title when the h1 is shared (a settings page: "Sync · Settings").
  documentTitle?: string | undefined;
  actions?: ReactNode;
  // back links a page that lives under another (docs/design.md: Import under Settings → Data).
  back?: { to: string; label: string };
  // narrow centres a single short task (sign-in, setup) under the brand mark.
  narrow?: boolean;
  // wide is the overview: the whole content width (87.5 rem, more past 1920 px), a visually hidden h1 and 16 px
  // between its parts; every other page keeps its body within 75 rem, centred (docs/design.md, Content).
  wide?: boolean;
  // header is a page's own top, holding its h1, for a page as wide as the content with 24 px between its parts (Rewind).
  header?: ReactNode;
  children?: ReactNode;
}

// Page is a view's top: its one h1, also the document title, so a screen reader announces where a link went.
export function Page({
  title,
  documentTitle,
  actions,
  back,
  narrow = false,
  wide = false,
  header,
  children,
}: Props) {
  const docTitle = documentTitle ?? title;
  useEffect(() => {
    document.title = `${docTitle} · Cassetta`;
  }, [docTitle]);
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
  if (header) {
    return (
      <div data-page className="flex flex-col gap-4 md:gap-6">
        {header}
        {children}
      </div>
    );
  }
  if (wide) {
    return (
      <div data-page className="flex flex-col gap-4">
        <h1 className="sr-only">{title}</h1>
        {children}
      </div>
    );
  }
  return (
    <div data-page className="mx-auto flex w-full max-w-300 flex-col gap-6">
      <div className="flex flex-col gap-2">
        {back && (
          <Link
            to={back.to}
            className="text-muted hover:text-fg -ml-1 flex w-fit items-center gap-1 rounded-md px-1 text-[0.8125rem] font-medium"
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
