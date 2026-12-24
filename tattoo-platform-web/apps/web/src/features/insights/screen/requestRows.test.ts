import { describe, expect, it } from "vite-plus/test";

import { NO_REQUESTS } from "./overviewFixtures.ts";
import { hasRequests, monthRows, replyTime } from "./requestRows.ts";
import { SIX_REQUESTS } from "./requestsFixtures.ts";

describe(monthRows, () => {
  it("lists the months newest first, back to the first one with a request", () => {
    expect.assertions(1);

    expect(monthRows(SIX_REQUESTS.months, "pt-PT").map(({ name, counts }) => [name, counts.received])).toStrictEqual([
      ["dezembro de 2026", 5],
      ["novembro de 2026", 0],
      ["outubro de 2026", 1],
    ]);
  });

  it("lists none when no month has a request", () => {
    expect.assertions(1);

    expect(monthRows(NO_REQUESTS.months, "pt-PT")).toStrictEqual([]);
  });
});

describe(replyTime, () => {
  it.each([
    [0, "1 minuto"],
    [35, "35 minutos"],
    [60, "1 hora"],
    [300, "5 horas"],
    [47 * 60, "47 horas"],
    [48 * 60, "2 dias"],
    [80 * 60, "3 dias"],
  ])("tells %i minutes as %s", (minutes, words) => {
    expect.assertions(1);

    expect(replyTime(minutes, "pt-PT")).toBe(words);
  });
});

describe(hasRequests, () => {
  it("is true for a request of this year, and for an older one that still waits", () => {
    expect.assertions(3);

    expect(hasRequests(NO_REQUESTS)).toBe(false);
    expect(hasRequests(SIX_REQUESTS)).toBe(true);
    expect(hasRequests({ ...NO_REQUESTS, waiting: 1 })).toBe(true);
  });
});
