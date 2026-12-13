import type { ButtonHTMLAttributes, ReactNode } from "react";

type Variant = "primary" | "secondary";

const variants: Record<Variant, string> = {
  primary: "bg-accent text-accent-fg hover:opacity-90 border-accent",
  secondary: "bg-surface text-fg hover:bg-surface-2 border-control-border",
};

export function Button({
  variant = "secondary",
  className = "",
  type = "button",
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant }) {
  return (
    <button
      type={type}
      className={`inline-flex min-h-9 items-center justify-center gap-2 rounded-md border px-3 py-1.5 text-sm font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-60 ${variants[variant]} ${className}`}
      {...rest}
    />
  );
}

// Card is a panel of a page: a section with a heading, so the page's outline lists it. geometry names it for the
// skeleton geometry test (e2e/tests/skeleton.spec.ts): its box must be the same loading and loaded.
// id makes it a link target (a page's section index); scroll-margin keeps its top clear of the window's edge.
export function Card({
  title,
  headingId,
  children,
  className = "",
  geometry,
  id,
}: {
  title: string;
  headingId: string;
  children: ReactNode;
  className?: string;
  geometry?: string;
  id?: string;
}) {
  return (
    <section
      id={id}
      aria-labelledby={headingId}
      data-geometry={geometry}
      className={`border-border bg-surface scroll-mt-6 rounded-lg border p-4 sm:p-5 ${className}`}
    >
      <h2 id={headingId} className="mb-3 text-lg font-semibold">
        {title}
      </h2>
      {children}
    </section>
  );
}

// Skeleton is a placeholder block of the loading layout (ADR-0005). It is decorative: the region around it is
// aria-busy and a status names what loads.
export function Skeleton({ className = "", name }: { className?: string; name?: string }) {
  return (
    <span
      aria-hidden="true"
      data-skeleton={name}
      className={`bg-skeleton block animate-pulse rounded ${className}`}
    />
  );
}
