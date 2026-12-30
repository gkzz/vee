import { posix as path } from "node:path";
import GithubSlugger from "github-slugger";
import { fromMarkdown } from "mdast-util-from-markdown";
import { gfmFromMarkdown } from "mdast-util-gfm";
import { toString } from "mdast-util-to-string";
import mermaid from "mermaid";
import { parseFragment } from "parse5";
import { gfm } from "micromark-extension-gfm";

const diagnostics = "docs/usage/diagnostics.md";

function* walk(node) {
  yield node;
  for (const child of node.children ?? node.childNodes ?? []) yield* walk(child);
}

function checkCodes(tree, codes, errors) {
  const index = tree.children.findIndex(n => n.type === "heading" && toString(n) === "Diagnostic codes");
  const table = tree.children.slice(index + 1).find(n => n.type === "table" || n.type === "heading");
  if (index < 0 || table?.type !== "table") {
    errors.push(`${diagnostics}: missing Diagnostic codes table`);
    return;
  }
  const seen = new Set();
  for (const row of table.children.slice(1)) {
    const code = toString(row.children[0]).trim();
    const location = `${diagnostics}:${row.position.start.line}`;
    if (seen.has(code)) errors.push(`${location}: duplicate ${code}`);
    if (!codes.has(code)) errors.push(`${location}: stale ${code}`);
    seen.add(code);
  }
  for (const code of codes) {
    if (!seen.has(code)) errors.push(`${diagnostics}:${table.position.start.line}: missing ${code}`);
  }
}

export async function check(files, codes) {
  const errors = [];
  const anchors = new Map();
  const targets = new Set(files.keys());
  const links = [];
  if (!files.has(diagnostics)) errors.push(`${diagnostics}: missing file`);
  for (const [file, source] of files) {
    for (let dir = path.dirname(file); dir !== "."; dir = path.dirname(dir)) targets.add(dir);
    if (source === null) continue;
    const tree = fromMarkdown(source, { extensions: [gfm()], mdastExtensions: [gfmFromMarkdown()] });
    if (file === diagnostics) checkCodes(tree, codes, errors);
    const slugger = new GithubSlugger();
    const ids = new Set();
    anchors.set(file, ids);
    const definitions = new Map();
    for (const node of tree.children) {
      if (node.type === "definition") definitions.set(node.identifier, node.url);
    }
    for (const node of walk(tree)) {
      const location = `${file}:${node.position.start.line}`;
      if (node.type === "heading") ids.add(slugger.slug(toString(node, { includeHtml: false })));
      if (node.type === "html") {
        for (const element of walk(parseFragment(node.value))) {
          for (const { name, value } of element.attrs ?? []) {
            if (name === "id" || (element.tagName === "a" && name === "name")) ids.add(value);
          }
        }
      }
      if (node.type === "code" && node.lang === "mermaid") {
        try {
          await mermaid.parse(node.value);
        } catch (error) {
          errors.push(`${location}: Mermaid: ${error.message}`);
        }
      }
      if (["link", "image", "linkReference", "imageReference"].includes(node.type)) {
        const url = node.url ?? definitions.get(node.identifier);
        if (url && !/^(?:[a-z][a-z0-9+.-]*:|\/)/i.test(url)) links.push({ file, location, url });
      }
    }
  }
  for (const { file, location, url } of links) {
    try {
      const [raw, fragment] = url.split("#", 2);
      const relative = decodeURIComponent(raw.split("?")[0]);
      let target = relative ? path.join(path.dirname(file), relative).replace(/\/$/, "") : file;
      if (!targets.has(target) && target !== ".") {
        errors.push(`${location}: missing target ${url}`);
        continue;
      }
      if (!files.has(target)) target = path.join(target, "README.md");
      if (fragment && anchors.has(target) && !anchors.get(target).has(decodeURIComponent(fragment))) {
        errors.push(`${location}: unknown anchor ${url}`);
      }
    } catch {
      errors.push(`${location}: malformed URL ${url}`);
    }
  }
  return errors;
}
