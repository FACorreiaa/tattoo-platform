import { defaultStringifySearch } from "@tanstack/react-router";

function isStringList(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === "string");
}

/**
 * The router's query string, except that a list of strings repeats its key (`?tag=a&tag=b`) instead of
 * being JSON-encoded: that is what the API reads and what a shared link should look like. The router's
 * default parser already reads repeated keys back into a list.
 */
function stringifySearch(search: Record<string, unknown>): string {
  const parts = Object.entries(search).map(([key, value]) =>
    isStringList(value)
      ? new URLSearchParams(value.map((item) => [key, item])).toString()
      : defaultStringifySearch({ [key]: value }).slice(1),
  );
  const query = parts.filter((part) => part !== "").join("&");
  return query === "" ? "" : `?${query}`;
}

export { stringifySearch };
