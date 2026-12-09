import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

// Run with `node tools/check-i18n.ts` (Node 22.18+ strips the types) or `pnpm check:i18n`.
// Exits 1 if a key is missing from any locale, or if a message is empty.

const LOCALES = ["pt-PT", "en", "es"] as const;
const MESSAGES_DIRECTORY = new URL("../apps/web/messages/", import.meta.url);

/** Message key to text. The `$schema` entry is the file's own metadata, not a message. */
function load(locale: string): Map<string, unknown> {
  const path = fileURLToPath(new URL(`${locale}.json`, MESSAGES_DIRECTORY));
  const parsed: unknown = JSON.parse(readFileSync(path, "utf8"));
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new TypeError(`${path} must be a JSON object`);
  }
  return new Map(Object.entries(parsed).filter(([key]) => key !== "$schema"));
}

function isBlank(text: unknown): boolean {
  return typeof text !== "string" || text.trim() === "";
}

const catalogs = new Map<string, Map<string, unknown>>();
const allKeys = new Set<string>();
for (const locale of LOCALES) {
  const catalog = load(locale);
  catalogs.set(locale, catalog);
  for (const key of catalog.keys()) {
    allKeys.add(key);
  }
}
const problems: string[] = [];

for (const [locale, catalog] of catalogs) {
  for (const key of [...allKeys].toSorted()) {
    const text = catalog.get(key);
    if (text === undefined) {
      const present = LOCALES.filter((other) => catalogs.get(other)?.has(key) === true);
      problems.push(`${locale}: missing "${key}" (present in ${present.join(", ")})`);
    } else if (isBlank(text)) {
      problems.push(`${locale}: "${key}" is empty`);
    }
  }
}

if (problems.length > 0) {
  console.error(`i18n check failed, ${problems.length} problem(s):\n${problems.map((line) => `  ${line}`).join("\n")}`);
  process.exit(1);
}
console.log(`i18n check passed: ${allKeys.size} keys in ${LOCALES.join(", ")}.`);
