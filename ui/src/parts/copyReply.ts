import { createElement } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { CopiedReply } from "./Reply";

function formatted(text: string): string {
  const page = document.createElement("div");
  const root = createRoot(page);
  flushSync(() => root.render(createElement(CopiedReply, { text })));
  const html = page.firstElementChild?.innerHTML ?? "";
  root.unmount();
  return html;
}

export async function copyReply(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.write([
      new ClipboardItem({ "text/plain": text, "text/html": formatted(text) }),
    ]);
    return true;
  } catch {
    return false;
  }
}
