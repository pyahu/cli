import type { APIRoute, GetStaticPaths } from "astro";
import { getCollection } from "astro:content";
import { hasMarkdownCopy, markdownCopy } from "../markdown";

// Every docs page as Markdown: /docs.md for /docs/, /docs/commands.md for /docs/commands/.
export const getStaticPaths = (async () =>
  (await getCollection("docs", hasMarkdownCopy)).map((entry) => ({
    params: { slug: entry.id },
    props: { entry }
  }))) satisfies GetStaticPaths;

export const GET: APIRoute = ({ props }) => markdownCopy(props.entry);
