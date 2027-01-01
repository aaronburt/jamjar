import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { createApi } from "./core/api";
import { createRouter } from "./core/router";
import { createSession, type SessionState } from "./core/session";
import { createStore } from "./core/store";
import "./main.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("The page has no root element.");
}

const router = createRouter({
  path: () => window.location.pathname,
  push: (path) => window.history.pushState(null, "", path),
  onBackOrForward: (listener) => window.addEventListener("popstate", listener),
});
const sessionStore = createStore<SessionState>({ known: false });
const session = createSession(
  createApi((address, init) => fetch(address, init)),
  sessionStore,
);
void session.load();

createRoot(root).render(
  <StrictMode>
    <App router={router} session={session} sessionStore={sessionStore} />
  </StrictMode>,
);
