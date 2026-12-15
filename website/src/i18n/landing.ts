export const content = {
  meta: {
    title: "Pyahu CLI | Run PostgreSQL and Kafka locally on k3d",
    description:
      "Run PostgreSQL, Valkey, Kafka, RabbitMQ, ZITADEL and Kafka Connect in a local k3d cluster from one project file.",
  },
  hero: {
    copy: "Describe your services in pyahu.yaml. Pyahu CLI starts them in a local Kubernetes cluster and gives your app the connection details.",
    requirement: "Requires Docker or Podman and k3d 5.x.",
  },
  example: [
    ["pyahu init", "Create pyahu.yaml"],
    ["pyahu doctor", "Check prerequisites"],
    ["pyahu up", "Start PostgreSQL"],
    ["pyahu services", "Check readiness"],
  ],
  install: {
    title: "Install Pyahu CLI",
    lead:
      "Releases are available for macOS, Linux and Windows. The install script and built-in upgrade verify the published checksum.",
    comments: {
      script: "# macOS and Linux",
      mise: "# pin the version in your project",
      go: "# requires Go 1.26+",
    },
    details: "Windows and other options",
    release: "Releases",
  },
  actions: {
    copy: "Copy command",
    copied: "Copied",
    copyError: "Select and copy the command above.",
  },
};
