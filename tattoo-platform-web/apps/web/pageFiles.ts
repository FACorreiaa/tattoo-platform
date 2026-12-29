import type { Plugin, Rolldown } from "vite-plus";

type Bundle = Rolldown.OutputBundle;

/** The chunks loaded with `starts`, these included, following static imports only: a dynamic one loads later. */
function loadedWith(starts: string[], bundle: Bundle): Set<string> {
  const seen = new Set<string>();
  const pending = [...starts];
  while (pending.length > 0) {
    const name = pending.pop();
    const chunk = name === undefined ? undefined : bundle[name];
    if (chunk?.type === "chunk" && !seen.has(chunk.fileName)) {
      seen.add(chunk.fileName);
      pending.push(...chunk.imports);
    }
  }
  return seen;
}

/**
 * Writes page-files.json, for the server: the scripts each of `routes` loads besides the app's own, by route. The
 * server names them in that page's HTML, so that they come with the app and not after it
 * (tattoo-platform-api/internal/platform/webapp/pagefiles.go). `routes` gives each route's source file.
 */
function pageFiles(routes: Record<string, string>): Plugin {
  return {
    name: "tp-page-files",
    apply: "build",
    generateBundle(_options, bundle) {
      const chunks = Object.values(bundle).filter((output) => output.type === "chunk");
      const always = loadedWith(
        chunks.filter(({ isEntry }) => isEntry).map(({ fileName }) => fileName),
        bundle,
      );
      const list = Object.entries(routes).map(([route, source]) => {
        // The router plugin splits a route: its page is the source file with a query behind it.
        const own = chunks.filter(
          ({ facadeModuleId }) => (facadeModuleId ?? "").split("?")[0]?.endsWith(`/${source}`) === true,
        );
        if (own.length === 0) {
          this.error(`${source} has no chunk; was the route renamed? Update pageFiles in vite.config.ts.`);
        }
        const names = own.map(({ fileName }) => fileName);
        return [route, [...loadedWith(names, bundle)].filter((name) => !always.has(name)).toSorted()];
      });
      this.emitFile({
        type: "asset",
        fileName: "page-files.json",
        source: `${JSON.stringify(Object.fromEntries(list))}\n`,
      });
    },
  };
}

export { pageFiles };
