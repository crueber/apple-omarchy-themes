import fs from "node:fs";
import path from "node:path";

const bindingsPath = path.resolve(
  "bindings/git.packden.us/crueber/apple-omarchy-themes/internal/service/omarchyservice.js"
);
const mainPath = path.resolve("src/main.js");

const bindingsSrc = fs.readFileSync(bindingsPath, "utf8");
const mainSrc = fs.readFileSync(mainPath, "utf8");

// Parse exported function signatures from generated omarchyservice.js
const sigs = new Map();
for (const m of bindingsSrc.matchAll(/export function ([A-Za-z0-9_]+)\(([^)]*)\)/g)) {
  const name = m[1];
  const rawParams = m[2].trim();
  const arity = rawParams ? rawParams.split(",").map((p) => p.trim()).filter(Boolean).length : 0;
  sigs.set(name, arity);
}

// Parse imported binding names from src/main.js
const importMatch = mainSrc.match(
  /import\s*\{([^}]*)\}\s*from\s*"\.\.\/bindings\/git\.packden\.us\/crueber\/apple-omarchy-themes\/internal\/service\/omarchyservice\.js"/
);
if (!importMatch) {
  console.error("ERROR: could not find omarchyservice.js import in src/main.js");
  process.exit(1);
}

const imported = importMatch[1]
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

const errors = [];
for (const name of imported) {
  if (!sigs.has(name)) {
    errors.push(`Imported binding ${name} does not exist in omarchyservice.js`);
  }
}

// Strip comments and strings roughly? Scan call sites carefully with paren/brace depth tracking.
function countTopLevelArgs(src, openIdx) {
  let depth = 0;
  let hasContent = false;
  let args = 0;
  let quote = null;
  let escaped = false;

  for (let i = openIdx + 1; i < src.length; i++) {
    const ch = src[i];
    if (quote) {
      if (escaped) {
        escaped = false;
        continue;
      }
      if (ch === "\\") {
        escaped = true;
        continue;
      }
      if (ch === quote) quote = null;
      continue;
    }
    if (ch === '"' || ch === "'" || ch === "`") {
      quote = ch;
      hasContent = true;
      continue;
    }
    if (ch === "(" || ch === "{" || ch === "[") {
      depth++;
      hasContent = true;
      continue;
    }
    if (ch === ")" || ch === "}" || ch === "]") {
      if (depth === 0 && ch === ")") {
        return hasContent ? args + 1 : 0;
      }
      depth--;
      continue;
    }
    if (ch === "," && depth === 0) {
      args++;
      continue;
    }
    if (!/\s/.test(ch)) {
      hasContent = true;
    }
  }
  return -1;
}

const body = mainSrc.slice(importMatch.index + importMatch[0].length);
for (const name of imported) {
  const expected = sigs.get(name);
  if (expected === undefined) continue;
  const re = new RegExp(`\\b${name}\\s*\\(`, "g");
  for (const m of body.matchAll(re)) {
    const openIdx = body.indexOf("(", m.index);
    const got = countTopLevelArgs(body, openIdx);
    if (got !== expected) {
      const line = mainSrc.slice(0, importMatch.index + importMatch[0].length + m.index).split("\n").length;
      errors.push(`src/main.js:${line}: ${name}() called with ${got} arg(s), expected ${expected}`);
    }
  }
}

if (errors.length > 0) {
  for (const err of errors) console.error("ERROR:", err);
  process.exit(1);
}

console.log(`check-bindings OK (${imported.length} service imports verified against omarchyservice.js)`);
