import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { App } from "./App";
import "./styles/index.css";
import { applyScheme, readScheme } from "./theme";

// The viewer's display preference applies before the first render (docs/design.md).
applyScheme(readScheme());

const root = document.getElementById("root");
if (!root) throw new Error("#root element missing from index.html");

createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
