import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter } from "react-router";

import { App } from "./App";
import { routes } from "./routes";
import "./styles/index.css";
import { followThemes, readAgain } from "./theme/page";

// The chosen theme applies before the first render (docs/design.md).
readAgain();
followThemes();

const root = document.getElementById("root");
if (!root) throw new Error("#root element missing from index.html");

createRoot(root).render(
  <StrictMode>
    <App router={createBrowserRouter(routes())} />
  </StrictMode>,
);
