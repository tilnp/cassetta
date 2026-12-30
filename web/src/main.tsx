import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { App } from "./App";
import "./styles/index.css";
import { applyLook } from "./theme/apply";
import { storedLook } from "./theme/stored";

// The chosen theme applies before the first render (docs/design.md).
applyLook(storedLook());

const root = document.getElementById("root");
if (!root) throw new Error("#root element missing from index.html");

createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
