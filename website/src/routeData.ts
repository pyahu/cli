import { defineRouteMiddleware } from "@astrojs/starlight/route-data";
import { hasMarkdownCopy } from "./markdown";

// A docs page names its Markdown copy, so a tool that reads the page finds the version without HTML.
export const onRequest = defineRouteMiddleware((context) => {
  const { entry, head } = context.locals.starlightRoute;
  if (hasMarkdownCopy(entry)) {
    head.push({ tag: "link", attrs: { rel: "alternate", type: "text/markdown", href: `/${entry.id}.md` } });
  }
});
