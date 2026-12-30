import type { QueryClient } from "@tanstack/react-query";

// The tabs of one browser share the session's cookie, so a sign-in or a sign-out in one changes what the server answers to
// all of them. Each tells the others at once over a BroadcastChannel, which reaches this browser and this origin only. A
// notice says what happened and nothing else: no data, and nothing a tab would have to believe about its rights, which
// the server decides on every request.
//
// ended: a tab's check found it. renewing and renewed: a tab is about to get another session for the browser, or has it, or
// has given up.
const NOTICES = ["signed-in", "signed-out", "ended", "renewing", "renewed"] as const;
export type Notice = (typeof NOTICES)[number];

const isNotice = (x: unknown): x is Notice => (NOTICES as readonly unknown[]).includes(x);

// One channel per query client: a channel doesn't hear what it sent itself.
const channels = new WeakMap<QueryClient, BroadcastChannel>();

// followTabs calls heed with every notice of another tab, until the function it returns is called. In a browser without
// BroadcastChannel, or one that refuses it (Firefox with cookies and site data blocked), nobody is told, and each tab learns
// of a change from its own checks (session.ts, viewer.ts).
export function followTabs(client: QueryClient, heed: (notice: Notice) => void): () => void {
  let channel: BroadcastChannel;
  try {
    channel = new BroadcastChannel("cassetta-session");
  } catch {
    return () => undefined;
  }
  channel.onmessage = (e: MessageEvent<unknown>) => {
    if (isNotice(e.data)) heed(e.data);
  };
  channels.set(client, channel);
  return () => {
    channel.close();
    if (channels.get(client) === channel) channels.delete(client);
  };
}

// tellTabs tells the browser's other tabs.
export function tellTabs(client: QueryClient, notice: Notice) {
  channels.get(client)?.postMessage(notice);
}
