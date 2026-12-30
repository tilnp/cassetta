import { readFileSync } from "node:fs";

import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { build, type Plugin } from "vite";
import { defineConfig } from "vitest/config";

import { releaseNotes } from "./src/features/about/changelog.ts";

const BOOT = "src/theme/boot.ts";

// themeBoot puts the script that sets the theme (ADR-0035) first into the page's head: a classic one, so the browser paints nothing before it has run. Vite
// bundles only module scripts of a page, so it is built on its own and added to the bundle as a hashed file. In development it is a module: the
// theme may come a moment late there.
function themeBoot(): Plugin {
  let building = false;
  return {
    name: "cassetta:theme-boot",
    configResolved(config) {
      building = config.command === "build";
    },
    async buildStart() {
      if (!building) return;
      const built = await build({
        root: import.meta.dirname,
        configFile: false,
        logLevel: "warn",
        build: { write: false, lib: { entry: BOOT, formats: ["iife"], name: "cassettaTheme" } },
      });
      const outputs = (Array.isArray(built) ? built : [built]).flatMap((b) =>
        "output" in b ? b.output : [],
      );
      const chunk = outputs.find((o) => o.type === "chunk");
      if (!chunk || outputs.length !== 1) throw new Error("the theme script isn't one file");
      this.emitFile({ type: "asset", name: "theme.js", source: chunk.code });
    },
    transformIndexHtml: {
      order: "post",
      handler(_, { bundle }) {
        const built = Object.values(bundle ?? {}).find(
          (o) => o.type === "asset" && o.names.includes("theme.js"),
        );
        if (building && !built) throw new Error("the theme script isn't in the bundle");
        const attrs = built ? { src: `/${built.fileName}` } : { type: "module", src: `/${BOOT}` };
        return [{ tag: "script", attrs, injectTo: "head-prepend" }];
      },
    },
  };
}

// aboutNotes writes what CASSETTA_BUILD_VERSION changed (the Dockerfile sets it) into the page's head as JSON, which readReleaseNotes
// (src/features/about/releaseNotes.ts) reads. No version, or none with a section in the changelog: nothing.
function aboutNotes(): Plugin {
  return {
    name: "cassetta:release-notes",
    transformIndexHtml() {
      const version = process.env["CASSETTA_BUILD_VERSION"];
      if (!version) return [];
      const changelog = readFileSync(`${import.meta.dirname}/../CHANGELOG.md`, "utf8");
      const blocks = releaseNotes(changelog, version);
      if (!blocks) return [];
      // "<" can't be in the element's text: it could end it, or the page's head for the server, which writes its own element there.
      const children = JSON.stringify({ version, blocks }).replaceAll("<", "\\u003c");
      const attrs = { type: "application/json", id: "cassetta-release-notes" };
      return [{ tag: "script", attrs, children, injectTo: "head" }];
    },
  };
}

export default defineConfig({
  plugins: [themeBoot(), aboutNotes(), react(), tailwindcss()],
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
  },
});
