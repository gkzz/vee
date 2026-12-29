import { execFileSync } from "node:child_process";
import { readFileSync, lstatSync } from "node:fs";
import { check } from "./check.mjs";

const run = (cmd, args) => execFileSync(cmd, args, { encoding: "utf8" });
const files = new Map();
for (const name of run("git", ["ls-files", "-z", "--cached", "--others", "--exclude-standard"]).split("\0")) {
  if (!name) continue;
  const stat = lstatSync(name, { throwIfNoEntry: false });
  if (stat) files.set(name, stat.isFile() && name.endsWith(".md") ? readFileSync(name, "utf8") : null);
}
const codes = new Set(run("go", ["run", "-buildvcs=false", "./utils/docs-lint"]).trim().split(/\r?\n/));
const errors = await check(files, codes);
for (const error of errors) console.error(error);
if (errors.length) process.exitCode = 1;
