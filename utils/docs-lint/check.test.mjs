import assert from "node:assert/strict";
import test from "node:test";
import { check } from "./check.mjs";

const table = `## Diagnostic codes

| Code | Cause |
| --- | --- |
| \`present\` | Example |

## Errors without diagnostic codes

| Message | Cause |
| --- | --- |
| \`other\` | Example |`;

function lint(markdown, diagnostics = table) {
  return check(new Map([
    ["docs/usage/diagnostics.md", diagnostics],
    ["README.md", markdown],
    ["docs/index.md", '# A \`heading\`!\n\n# A heading\n\n<a name="legacy"></a>'],
  ]), new Set(["present"]));
}

test("reports missing, stale and duplicate codes with their source", async () => {
  const errors = await lint("", table.replace("present", "old").replace("\n## Errors", "| `old` | Duplicate |\n\n## Errors"));
  for (const problem of ["missing present", "stale old", "duplicate old"]) {
    assert.ok(errors.some(line => line.includes("diagnostics.md:") && line.includes(problem)), problem);
  }
});

test("resolves local, reference, directory and explicit anchors and ignores examples", async () => {
  assert.deepEqual(await lint(`# Start

[local](#start) [first](docs/index.md#a-heading) [second](docs/index.md#a-heading-1)
[alias](docs/index.md#legacy) [external](https://example.invalid/) [dir](docs/)

~~~md
[ignored](missing.md)
~~~
`), []);
  const errors = await lint("[broken](gone.md) [anchor][ref]\n\n[ref]: docs/index.md#gone");
  assert.equal(errors.length, 2);
  assert.match(errors.join("\n"), /README.md:1.*gone.md/);
  assert.match(errors.join("\n"), /README.md:1.*#gone/);
});

test("parses Mermaid syntax and locates the failing fence", async () => {
  const errors = await lint("~~~mermaid\nflowchart TD\n A --> B\n~~~\n\n~~~mermaid\nflowchart TD\n B --> [\n~~~");
  assert.equal(errors.length, 1);
  assert.match(errors[0], /README.md:6.*Mermaid/);
});

test("indexes actual HTML id and anchor name attributes, including unquoted values", async () => {
  const files = new Map([
    ["docs/usage/diagnostics.md", table],
    ["README.md", "[span](docs/index.md#span-id) [anchor](docs/index.md#bare-name) [nested](docs/index.md#nested)"],
    ["docs/index.md", '<div><span id="span-id"></span><b ID = nested></b></div>\n<a name=bare-name></a>'],
  ]);
  assert.deepEqual(await check(files, new Set(["present"])), []);
});

test("does not treat data-id or attribute text as an HTML anchor", async () => {
  const files = new Map([
    ["docs/usage/diagnostics.md", table],
    ["README.md", "[fake](docs/index.md#fake) [quoted](docs/index.md#quoted) [wrong](docs/index.md#wrong)"],
    ["docs/index.md", '<a data-id="fake" title=\'id="quoted"\'></a><span name=wrong></span>'],
  ]);
  const errors = await check(files, new Set(["present"]));
  assert.equal(errors.length, 3);
  assert.match(errors.join("\n"), /#wrong/);
  assert.match(errors.join("\n"), /#fake/);
  assert.match(errors.join("\n"), /#quoted/);
});

test("slugs inline HTML headings by visible text and counts duplicate headings", async () => {
  const markdown = "## <em>Overview</em>\n\n## Overview\n\n";
  assert.deepEqual(await lint(markdown + "[first](#overview) [second](#overview-1)"), []);
  const errors = await lint(markdown + "[raw tags](#emoverviewem)");
  assert.equal(errors.length, 1);
  assert.match(errors[0], /emoverviewem/);
});
