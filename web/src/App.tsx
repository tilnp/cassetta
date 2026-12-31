import { QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";
import { RouterProvider, type RouterProviderProps } from "react-router";

import { createQueryClient } from "./api/query";

// router is made once, outside of React: it listens to the browser's history from then on.
export function App({ router }: Pick<RouterProviderProps, "router">) {
  const [client] = useState(createQueryClient);
  return (
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  );
}
