import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import starlightLlmsTxt from "starlight-llms-txt";

const site = "https://cli.pyahu.io";

// The docs pages in menu order. The sidebar and llms.txt both come from this list, and llms.txt links each page
// to its Markdown copy (src/pages/[...slug].md.ts).
const sections = [
  {
    label: "Start here",
    items: [
      { label: "Getting started", slug: "docs", about: "create a local stack and connect an application to its services" },
      { label: "Installation", slug: "docs/installation", about: "install the CLI on macOS, Linux or Windows, with its local dependencies" },
      { label: "Configuration", slug: "docs/configuration", about: "services, ports, resources and local credentials in `pyahu.yaml`" },
      { label: "Commands", slug: "docs/commands", about: "every command and flag, JSON output and exit codes" },
      { label: "Troubleshooting", slug: "docs/troubleshooting", about: "checks for ports, resources, certificates, services and Kafka Connect" }
    ]
  },
  {
    label: "Guides",
    items: [
      { label: "Kafka Connect & Debezium", slug: "docs/kafka-connect-debezium", about: "source and sink connectors in the local Kafka Connect" },
      { label: "Local certificates", slug: "docs/certificates", about: "the local CA and TLS for `localhost` and `*.localhost`" },
      { label: "Backup & restore", slug: "docs/backup-restore", about: "dump the local PostgreSQL and restore a local or S3 file" },
      { label: "Remote kubectl access", slug: "docs/cloud-access", about: "sign in and get namespace-scoped kubectl access to an environment your organization has enabled" }
    ]
  }
];

const pageLinks = sections.flatMap((s) => [
  `**${s.label}**`,
  "",
  ...s.items.map((i) => `- [${i.label}](${site}/${i.slug}.md): ${i.about}.`),
  ""
]);

export default defineConfig({
  site,
  integrations: [
    starlight({
      title: "Pyahu CLI",
      description: "Run local application services on k3d from one project file.",
      // The site's card when a page is shared; Starlight already sets twitter:card to summary_large_image.
      head: [
        { tag: "script", attrs: { src: "https://initializer.pyahu.io/signals-v1.js", integrity: "sha384-HMDH6Tokm836tiwsXGNZMFwBtzL/sG3DBDGUWy9Wn73QA6LpQY4644Ue7CMMgPKq", crossorigin: "anonymous", referrerpolicy: "no-referrer", defer: true } },
        { tag: "meta", attrs: { property: "og:image", content: `${site}/og.png` } },
        { tag: "meta", attrs: { property: "og:image:width", content: "1200" } },
        { tag: "meta", attrs: { property: "og:image:height", content: "630" } },
        { tag: "meta", attrs: { property: "og:image:alt", content: "Pyahu CLI: run the services your app needs, keep the setup in one file" } },
      ],
      favicon: "/favicon.svg",
      logo: {
        src: "./src/assets/pyahu-logo.svg",
        alt: "Pyahu",
        replacesTitle: false
      },
      locales: { root: { label: "English", lang: "en" } },
      components: { SiteTitle: "./src/components/SiteTitle.astro" },
      customCss: ["./src/styles/starlight.css"],
      social: [{ icon: "github", label: "GitHub", href: "https://github.com/pyahu/cli" }],
      // Each docs page names its Markdown copy in the head.
      routeMiddleware: "./src/routeData.ts",
      sidebar: sections.map((s) => ({ label: s.label, items: s.items.map(({ label, slug }) => ({ label, slug })) })),
      plugins: [
        starlightLlmsTxt({
          description:
            "Pyahu CLI runs the services an application needs (PostgreSQL, ZITADEL, RabbitMQ, Valkey, Kafka, " +
            "Kafka Connect, Kafka UI and Grafana LGTM) in a local k3d cluster, from one `pyahu.yaml` file. " +
            "It is for local development and validation, not production.",
          details: [
            "Read [Getting started](" + site + "/docs.md) first, then [Commands](" + site + "/docs/commands.md) for",
            "every flag, the JSON output and the exit codes. In a script or an agent, pass `--no-input` and `-o json`:",
            "the JSON goes to stdout, errors and notices go to stderr, and the exit code says which kind of failure it was.",
            "",
            "Each page below links to its Markdown copy, so read only the page a task needs.",
            "",
            ...pageLinks,
            "The rest of Pyahu Community:",
            "",
            "- [Pyahu Community](https://pyahu.io/llms.txt): every project, which one fits which task and how they connect.",
            "- [Pyahu Initializer](https://initializer.pyahu.io/llms.txt): production guides for Spring Boot services and a generator for tested starter projects.",
            "- [Pyahu Toolchain](https://toolchain.pyahu.io/llms.txt): the development tools, by profile, managed with mise.",
            "- [Open Cluster Foundation](https://ocf.pyahu.io/llms.txt): the Kubernetes foundation for production."
          ].join("\n"),
          promote: ["docs", "docs/commands"],
          // The "Section titled" anchor next to each heading is noise in plain text.
          customSelectors: { all: [".sl-anchor-link"] }
        })
      ]
    })
  ]
});
