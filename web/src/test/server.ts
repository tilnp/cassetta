import { setupServer } from "msw/node";

// The MSW server every component test shares (src/test/setup.ts starts it). A test adds its handlers with
// server.use(); a request no handler answers fails the test.
export const server = setupServer();
