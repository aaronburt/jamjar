import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, test } from "vitest";
import { CopiedReply, Reply, SpokenReply } from "./Reply";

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

test("a copied reply is plain HTML without the page's classes", () => {
  const copied = renderToStaticMarkup(
    createElement(CopiedReply, {
      text: "# Jam\n\n**Plum** *now* [shop](https://example.com) `x`\n\n- [x] packed\n- [ ] sent\n\n| a | b |\n| --- | ---: |\n| 1 | 2 |\n\n<script>alert(1)</script>\n\n![Chart](https://example.com/a.png) [local](/api)",
    }),
  );
  const inside = copied.replace(/^<div[^>]*>|<\/div>$/g, "");
  expect(inside).not.toMatch(/class=|data-|<div|<svg|<img|<script/);
  for (const piece of [
    "<h1>Jam</h1>",
    "<strong>Plum</strong> <em>now</em>",
    '<a href="https://example.com/">shop</a>',
    "<code>x</code>",
    "☑ packed",
    "☐ sent",
    "<td>1</td>",
    '<td style="text-align:right">2</td>',
    '<a href="https://example.com/a.png">Chart</a>',
    "local",
  ]) {
    expect(inside).toContain(piece);
  }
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
