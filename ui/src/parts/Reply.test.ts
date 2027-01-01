import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, test } from "vitest";
import { Reply, SpokenReply } from "./Reply";

const html = (text: string) =>
  renderToStaticMarkup(createElement(Reply, { text }));
const spoken = (text: string) =>
  renderToStaticMarkup(createElement(SpokenReply, { text }));

test.each([
  ["**cheap**", /<strong[^>]*>cheap<\/strong>/],
  ["## Result", /<h4[^>]*>Result<\/h4>/],
  ["- one\n- two", /<ul[^>]*>\s*<li[^>]*>one<\/li>\s*<li[^>]*>two<\/li>/],
  ["3. three", /<ol start="3"[^>]*>/],
  ["`ls`", /<code[^>]*>ls<\/code>/],
  ["```sh\nls -l\n```", /<pre[^>]*><code[^>]*>ls -l\n<\/code><\/pre>/],
  [
    "| a | b |\n| --- | ---: |\n| 1 | 2 |",
    /<td class="[^"]*text-right[^"]*">2/,
  ],
  ["- [x] packed", /Done:<\/span> packed/],
])("%j is formatted", (text, expected) => {
  expect(html(text)).toMatch(expected);
});

test("single line breaks and br tags start a new line", () => {
  expect(html("one\ntwo<br>three")).toMatch(/one<br\/>\s*two<br\/>\s*three/);
});

test("raw HTML is shown as text", () => {
  const shown = html(
    "<script>alert(1)</script>\n\nHi <b onclick='x()'>you</b>",
  );
  expect(shown).toContain("&lt;script&gt;");
  expect(shown).not.toMatch(/<script|<b /);
});

test("a picture becomes a link and is never loaded", () => {
  const shown = html("![Chart](https://example.com/a.png)");
  expect(shown).not.toContain("<img");
  expect(shown).toMatch(/<a href="https:\/\/example\.com\/a\.png"[^>]*>Chart/);
});

test.each([
  "javascript:alert(1)",
  "/api/session",
  "report.csv",
  "//example.com",
])("a link to %s is only text", (address) => {
  const shown = html(`[Open](${address})`);
  expect(shown).toContain("Open");
  expect(shown).not.toContain("<a ");
});

test("the spoken reply has the words without marks or links", () => {
  const said = spoken("**Done.** See [the page](https://example.com).");
  expect(said).toContain("<p>Done. See the page.</p>");
});

test("half-written bold is already bold while a reply is written", () => {
  const shown = renderToStaticMarkup(
    createElement(Reply, { text: "The **Bosch", writing: true }),
  );
  expect(shown).toMatch(/<strong[^>]*>Bosch<\/strong>/);
});

test("a single tilde is not a strike-through", () => {
  expect(html("20~25 or 30~35")).toContain("20~25 or 30~35");
});
