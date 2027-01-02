import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { createApi } from "./core/api";
import { browserPasskeys } from "./core/browser-passkeys";
import { browserUploads } from "./core/browser-uploads";
import { createDevices, noDevices, type DevicesState } from "./core/devices";
import { createDrafts } from "./core/drafts";
import { createJobs, emptyJobs, type JobsState } from "./core/jobs";
import { createLive } from "./core/live";
import { createRouter } from "./core/router";
import { createSession, type SessionState } from "./core/session";
import { createStore } from "./core/store";
import { createTheme } from "./core/theme";
import "./main.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("The page has no root element.");
}

const themeKey = "jamjar-theme";
const theme = createTheme({
  read: () => localStorage.getItem(themeKey),
  write: (choice) => localStorage.setItem(themeKey, choice),
  show(choice) {
    if (choice === "device") {
      delete document.documentElement.dataset.theme;
    } else {
      document.documentElement.dataset.theme = choice;
    }
  },
});

const router = createRouter({
  path: () => window.location.pathname,
  push: (path) => window.history.pushState(null, "", path),
  onBackOrForward: (listener) => window.addEventListener("popstate", listener),
});
const sessionStore = createStore<SessionState>({ known: false });
const api = createApi((address, init) => fetch(address, init));
const session = createSession(api, sessionStore, browserPasskeys);
const jobsStore = createStore<JobsState>(emptyJobs);
const jobs = createJobs(
  api,
  browserUploads,
  jobsStore,
  () => void session.check(),
);

const draftKey = (chat: string) => `jamjar-draft-${chat}`;
const drafts = createDrafts(
  jobs,
  {
    read: (chat) => localStorage.getItem(draftKey(chat)),
    write(chat, draft) {
      try {
        localStorage.setItem(draftKey(chat), draft);
      } catch {
        localStorage.removeItem(draftKey(chat));
      }
    },
    remove: (chat) => localStorage.removeItem(draftKey(chat)),
  },
  Date.now,
);
let deletedBefore = jobsStore.get().deleted;
jobsStore.subscribe(() => {
  const { deleted } = jobsStore.get();
  if (deleted !== deletedBefore) {
    deletedBefore = deleted;
    drafts.drop(deleted);
  }
});

const devicesStore = createStore<DevicesState>(noDevices);
const devices = createDevices(
  api,
  devicesStore,
  browserPasskeys,
  () => void session.check(),
);

const live = createLive({
  connect(hearing) {
    const address = new URL("/api/live", window.location.href);
    address.protocol = address.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(address);
    socket.addEventListener("open", hearing.opened);
    socket.addEventListener("message", (message: MessageEvent<string>) =>
      hearing.message(message.data),
    );
    socket.addEventListener("close", (closed) => hearing.closed(closed.code));
    return () => socket.close();
  },
  wait(milliseconds, then) {
    const waiting = setTimeout(then, milliseconds);
    return () => clearTimeout(waiting);
  },
  onEvent: jobs.hear,
  onConnected() {
    jobs.connection(false);
    void jobs.load().then(() => {
      if (jobsStore.get().settings?.time_zone === "") {
        void jobs.saveSettings({
          time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        });
      }
    });
    const open = jobsStore.get().open;
    if (open) {
      void jobs.open(open.id);
    }
  },
  onLost() {
    jobs.connection(true);
    void session.check();
  },
  onSignedOut: () => void session.check(),
});

let signedIn = false;
sessionStore.subscribe(() => {
  const state = sessionStore.get();
  const now = state.known && state.signedIn;
  if (now === signedIn) {
    return;
  }
  signedIn = now;
  if (now) {
    live.start();
    return;
  }
  live.stop();
  jobs.clear();
  devices.clear();
});
void session.load();

createRoot(root).render(
  <StrictMode>
    <App
      router={router}
      session={session}
      sessionStore={sessionStore}
      jobs={jobs}
      jobsStore={jobsStore}
      drafts={drafts}
      devices={devices}
      devicesStore={devicesStore}
      theme={theme}
    />
  </StrictMode>,
);
