import type { CollectionEntry } from "astro:content";

// Every docs page is also served as Markdown at /<id>.md, for AI tools that read a URL. The copy is the page's
// source with its title as the first heading and a line that points to the index of every page.
const index =
  "> Every page of Pyahu CLI: https://cli.pyahu.io/llms.txt. " +
  "Every Pyahu Community project: https://pyahu.io/llms.txt.\n\n";

export const hasMarkdownCopy = (entry: CollectionEntry<"docs">): boolean =>
  entry.id !== "404" && !entry.data.draft && Boolean(entry.body?.trim());

export function markdownCopy(entry: CollectionEntry<"docs">): Response {
  const body = (entry.body ?? "").replace(/^<!--.*-->\n/gm, "").trim();
  return new Response(`${index}# ${entry.data.title}\n\n${body}\n`, {
    headers: { "Content-Type": "text/markdown; charset=utf-8" }
  });
}
