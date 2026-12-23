import { fireEvent, screen } from "@testing-library/react";

import type { SeenRequest } from "@/testing/stubApi.ts";

/** The bodies sent to `key`, in order. */
function bodies(seen: readonly SeenRequest[], key: string): unknown[] {
  return seen.filter((request) => request.key === key).map(({ body }) => body);
}

function press(name: string): void {
  fireEvent.click(screen.getByRole("button", { name }));
}

/** The words that describe a field, as `aria-describedby` points at them; undefined for a field without any. */
function hintOf(field: HTMLElement | undefined): string | undefined {
  const id = field?.getAttribute("aria-describedby");
  return typeof id === "string" ? (document.querySelector(`#${CSS.escape(id)}`)?.textContent ?? undefined) : undefined;
}

/** The message a field marked invalid points at; undefined for a valid one. */
function errorOf(field: HTMLElement | undefined): string | undefined {
  return field?.getAttribute("aria-invalid") === "true" ? hintOf(field) : undefined;
}

/** `text` as Testing Library reads it: `Intl` puts thin and hard spaces around dashes and signs. */
function plain(text: string | null | undefined): string {
  return (text ?? "").replaceAll(/\s/gu, " ");
}

/** The `to` minus the `from` of a query string, in ms. */
function rangeOf(query: string | undefined): number {
  const params = new URLSearchParams(query);
  return Date.parse(params.get("to") ?? "") - Date.parse(params.get("from") ?? "");
}

export { bodies, errorOf, hintOf, plain, press, rangeOf };
