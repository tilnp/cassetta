import type { Schemas } from "./api/client";

export type TimeframeKind = Schemas["TimeframeKind"];

// Every kind in the API's order (TimeframeKind in docs/api/openapi.yaml), with its label.
export const TIMEFRAME_KINDS: readonly (readonly [TimeframeKind, string])[] = [
  ["last-7-days", "Last 7 days"],
  ["last-30-days", "Last 30 days"],
  ["last-365-days", "Last 365 days"],
  ["day", "Any day"],
  ["week", "Any week"],
  ["month", "Any month"],
  ["year", "Any year"],
  ["custom", "Custom range"],
  ["all-time", "All time"],
];
