import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { commands } from "./app/commands";
import { EventsProvider } from "./app/events";
import { routes } from "./app/routes";
import { Shell } from "./app/Shell";
import "./styles/tokens.css";
import "./styles/base.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <EventsProvider>
      <Shell routes={routes} commands={commands} />
    </EventsProvider>
  </StrictMode>,
);
