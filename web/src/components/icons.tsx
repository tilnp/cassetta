import type { ReactNode, SVGProps } from "react";

// Cassetta's icons (docs/design.md): a 24 × 24 grid drawn at 20 px (1.25 rem: sizes are px at the default root size), 1.5 px strokes with square caps and mitred joins,
// in currentColor. They are decorative: the control or text next to one names it.
type IconProps = Omit<SVGProps<SVGSVGElement>, "children"> & { size?: number };

function Icon({
  size = 20,
  className = "",
  children,
  ...rest
}: IconProps & { children: ReactNode }) {
  return (
    <svg
      aria-hidden="true"
      focusable="false"
      style={{ width: `${String(size / 16)}rem`, height: `${String(size / 16)}rem` }}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.5}
      strokeLinecap="square"
      strokeLinejoin="miter"
      className={`shrink-0 ${className}`}
      {...rest}
    >
      {children}
    </svg>
  );
}

// The brand mark: a cassette with two reels and the tape window between them.
export function CassetteIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2.75" y="5.75" width="18.5" height="12.5" rx="2.5" />
      <circle cx="8" cy="11" r="1.75" />
      <circle cx="16" cy="11" r="1.75" />
      <path d="M9.75 11h4.5" />
      <path d="M6.75 18.25l1.5-3h7.5l1.5 3" />
    </Icon>
  );
}

// Home: three bars rising from a baseline.
export function BarsIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3.75 20.25h16.5" />
      <path d="M6.75 16.5v-4.5M12 16.5V7.5M17.25 16.5V3.75" />
    </Icon>
  );
}

// Help: a question mark in a circle.
export function HelpIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="8.25" />
      <path d="M9.75 9.75a2.25 2.25 0 1 1 3.4 1.94c-.75.44-1.15.9-1.15 1.56M12 16v.01" />
    </Icon>
  );
}

// Info: an i in a circle.
export function InfoIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="8.25" />
      <path d="M12 11.25v4.5M12 8v.01" />
    </Icon>
  );
}

// Rewind: two triangles pointing left, touching.
export function RewindIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 6.25v11.5L3.75 12zM20.25 6.25v11.5L12 12z" />
    </Icon>
  );
}

// Settings: two slider tracks with square knobs.
export function SlidersIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3.75 7.5h5.5M13.75 7.5h6.5M3.75 16.5h10.5M18.75 16.5h1.5" />
      <rect x="9.25" y="5" width="4.5" height="5" />
      <rect x="14.25" y="14" width="4.5" height="5" />
    </Icon>
  );
}

// Import: an open tray with an arrow dropping into it.
export function TrayInIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 3.75v9M8.25 9.25L12 13l3.75-3.75" />
      <path d="M3.75 13.5v6.75h16.5V13.5M3.75 13.5h4.5l1.5 2.25h4.5l1.5-2.25h4.5" />
    </Icon>
  );
}

export function SunIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="3.75" />
      <path d="M12 2.75v2M12 19.25v2M2.75 12h2M19.25 12h2M5.5 5.5l1.4 1.4M17.1 17.1l1.4 1.4M5.5 18.5l1.4-1.4M17.1 6.9l1.4-1.4" />
    </Icon>
  );
}

export function MoonIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M19.5 14.5A7.75 7.75 0 0 1 9.5 4.5a7.75 7.75 0 1 0 10 10z" />
    </Icon>
  );
}

// System: a disc, half filled.
export function HalfDiscIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="8.25" />
      <path d="M12 3.75a8.25 8.25 0 0 1 0 16.5z" fill="currentColor" stroke="none" />
    </Icon>
  );
}

export function AlertIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 3.5l9.25 16.25H2.75z" />
      <path d="M12 9.5v4.5M12 16.75v.5" />
    </Icon>
  );
}

export function ChevronDownIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M5.5 9.5L12 16l6.5-6.5" />
    </Icon>
  );
}

export function ChevronLeftIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14.5 5.5L8 12l6.5 6.5" />
    </Icon>
  );
}

export function ChevronRightIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M9.5 5.5L16 12l-6.5 6.5" />
    </Icon>
  );
}

// Close: two crossed strokes.
export function CloseIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M6 6l12 12M18 6L6 18" />
    </Icon>
  );
}
