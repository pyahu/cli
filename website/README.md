# Pyahu CLI website

The English-only product website and Starlight documentation for https://cli.pyahu.io.
The landing page is at `/` and documentation is at `/docs/`.

```sh
cd website
npm ci
npm run dev
# http://localhost:4321
npm run check
npm run build
```

The design follows Pyahu Platform: deep navy and blue, Space Grotesk and IBM Plex
Mono served locally, shared Pyahu icon geometry and editorial spacing. The CLI has its own terminal
identity with cyan accents, a vertical command walkthrough, a service inventory
and an inset ecosystem panel. There is no full-width strip below the hero. The hero combines the product introduction and the three real commands in a single
open workflow. There is no separate terminal illustration or repeated quickstart
section. Installation commands and clipboard controls live in the installation
section; the hero has one primary install action and a secondary documentation link.

- `src/components/Landing.astro`: product page, keyboard-operable installation
  tabs and clipboard button with success/failure feedback.
- `src/layouts/BaseLayout.astro`: navigation, mobile menu, language links and SEO.
- `src/i18n/landing.ts`: landing-page copy; only the English entry is rendered.
- `src/styles/global.css`: responsive marketing design.
- `src/styles/starlight.css`: documentation theme; existing content, search,
  language selection and light/dark modes are preserved.
- `public/install.sh`: existing installer, unchanged by the redesign.

The website build outputs static files into `dist/`. The existing Cloudflare
configuration and publishing flow are retained. `website.yml` runs type checking
and the complete site build for website changes on main and pull requests.

Product scope: Kubernetes local development and validation. Foundation and Cloud
are complementary platform products, and the Initializer generates projects that use the CLI.
No claim that local development configuration is production-ready.
