import type { ComponentProps, CSSProperties, ReactNode } from "react";
import { Link, type LinkProps } from "react-router";

// Buttons (docs/design.md): primary (one per region, the accent fill), secondary (the default), ghost (toolbars,
// "Show more") and danger (destructive). 36 px tall, square-rounded.
type Variant = "primary" | "secondary" | "ghost" | "danger";

const variants: Record<Variant, string> = {
  primary: "bg-accent text-accent-fg border-accent font-semibold hover:opacity-90",
  secondary: "bg-surface text-fg border-control-border hover:bg-surface-2",
  ghost: "text-muted border-transparent hover:text-fg hover:bg-surface-2",
  danger: "bg-surface text-danger border-danger hover:bg-surface-2",
};

function buttonClass(variant: Variant, className: string): string {
  return `inline-flex min-h-9 items-center justify-center gap-2 rounded-md border px-3 py-1.5 text-sm font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-60 ${variants[variant]} ${className}`;
}

export function Button({
  variant = "secondary",
  className = "",
  type = "button",
  ...rest
}: ComponentProps<"button"> & { variant?: Variant }) {
  return <button type={type} className={buttonClass(variant, className)} {...rest} />;
}

// ButtonLink is a link (it goes somewhere) that looks like a button, for a view's next step.
export function ButtonLink({
  variant = "secondary",
  className = "",
  ...rest
}: LinkProps & { variant?: Variant }) {
  return <Link className={buttonClass(variant, className)} {...rest} />;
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
  dense = false,
  info,
}: {
  title: string;
  headingId: string;
  children: ReactNode;
  className?: string;
  geometry?: string;
  id?: string;
  // dense: 16 px padding and 8 px under the title at every width (the overview's cards, so it fits one screen).
  dense?: boolean;
  // info is an InfoButton beside the title; what it opens hangs under the title and is at most as wide as the card.
  info?: ReactNode;
}) {
  return (
    <section
      id={id}
      aria-labelledby={headingId}
      data-geometry={geometry}
      className={`border-border bg-surface scroll-mt-6 rounded-lg border ${dense ? "p-4" : "p-4 sm:p-5"} ${className}`}
    >
      <div className={`${dense ? "mb-2" : "mb-3"} relative flex h-fit items-center gap-1`}>
        <h2 id={headingId} className="text-[0.9375rem] leading-5 font-semibold">
          {title}
        </h2>
        {info}
      </div>
      {children}
    </section>
  );
}

// CardPart is a titled part of a card (a region of its own, as the card is).
export function CardPart({
  title,
  id,
  children,
}: {
  title: string;
  id: string;
  children: ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="border-border flex flex-col gap-2 border-t pt-4">
      <h3 id={id} className="text-sm font-semibold">
        {title}
      </h3>
      {children}
    </section>
  );
}

// Skeleton is a placeholder block of the loading layout (ADR-0005). It is decorative: the region around it is
// aria-busy and a status names what loads.
export function Skeleton({
  className = "",
  name,
  style,
}: {
  className?: string;
  name?: string;
  style?: CSSProperties;
}) {
  return (
    <span
      aria-hidden="true"
      data-skeleton={name}
      style={style}
      className={`bg-skeleton block animate-pulse rounded ${className}`}
    />
  );
}
