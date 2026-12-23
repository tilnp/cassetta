import { focusManager } from "@tanstack/react-query";

// overviewRefresh keeps an open overview current (question 47): its statistics are asked for again every 15 minutes
// while the tab is visible and each time it becomes visible, so a rolling timeframe moves on after midnight and a
// scheduled sync's listens show. Nothing is asked for while the tab is hidden: the interval pauses there, and so does the
// refetch on a reconnect, which would come in a hidden tab too.
export const overviewRefresh = {
  refetchInterval: 15 * 60_000,
  refetchOnWindowFocus: "always",
  refetchOnReconnect: () => focusManager.isFocused(),
} as const;
