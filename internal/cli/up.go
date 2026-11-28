package cli

import (
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/pyahu/cli/internal/certs"
	"github.com/pyahu/cli/internal/doctor"
)

func (a *app) newUpCmd() *cobra.Command {
	var skipWait bool
	cmd := &cobra.Command{
		Use:   "up",
		Short: "Create or reconcile the local Pyahu cluster",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.loadStack()
			if err != nil {
				return usageError(err.Error())
			}
			a.reportConfig(loaded)
			stack := loaded.Data
			ctx := cmd.Context()
			rt := a.deps.newRuntime(a.opts)

			var checks []doctor.Check
			if err := a.phase("Checking local dependencies", func() (string, error) {
				clusterExists := false
				if err := rt.CheckInstalled(); err == nil {
					exists, err := rt.Exists(ctx, stack.Cluster.Name)
					if err != nil {
						return "", dependencyError(err.Error())
					}
					clusterExists = exists
				}
				checks = a.deps.runDoctor(ctx, stack, clusterExists)
				return "", nil
			}); err != nil {
				return err
			}
			a.printWarnings(checks)
			if !doctor.Healthy(checks) {
				if a.opts.output == "json" {
					if err := writeJSON(a.opts.out, map[string]any{"event": "preflight.failed", "checks": checks}); err != nil {
						return err
					}
					return guidedDependencyError("preflight failed")
				}
				for _, check := range checks {
					if !check.OK {
						a.renderCheck(check)
					}
				}
				return guidedDependencyError("preflight failed")
			}

			if err := a.phase("Provisioning k3d cluster "+stack.Cluster.Name, func() (string, error) {
				created, err := rt.Create(ctx, stack, loaded.Dir)
				if err != nil {
					return "", clusterError(err.Error())
				}
				if created {
					return "Cluster " + stack.Cluster.Name + " created", nil
				}
				return "Cluster " + stack.Cluster.Name + " reused", nil
			}); err != nil {
				return err
			}

			kubeconfig, err := rt.Kubeconfig(ctx, stack.Cluster.Name)
			if err != nil {
				return clusterError(err.Error())
			}
			client, err := a.deps.newKube(kubeconfig)
			if err != nil {
				return clusterError(err.Error())
			}

			if err := a.phase("Waiting for the Kubernetes API", func() (string, error) {
				if err := client.WaitForAPI(ctx, 2*time.Minute); err != nil {
					return "", clusterError(err.Error())
				}
				return "", nil
			}); err != nil {
				return err
			}

			var trust *certs.TrustPaths
			if err := a.phase("Configuring services: "+strings.Join(stack.EnabledServices(), ", "), func() (string, error) {
				if err := client.ApplyStack(ctx, stack, loaded.Dir); err != nil {
					return "", serviceError(err.Error())
				}
				if stack.LocalTLSRequired() {
					_, caPEM, err := certs.EnsureCA()
					if err != nil {
						return "", serviceError(err.Error())
					}
					paths, err := certs.WriteTrust(loaded.Dir, caPEM)
					if err != nil {
						return "", serviceError("write the local trust files: " + err.Error())
					}
					trust = &paths
				}
				return "", nil
			}); err != nil {
				return err
			}

			var warnings []string
			if !skipWait && stack.PostgresEnabled() {
				if err := a.phase("Preparing PostgreSQL databases", func() (string, error) {
					if err := client.ReconcilePostgresDatabases(ctx, stack, loaded.Dir); err != nil {
						return "", serviceError(err.Error())
					}
					return "", nil
				}); err != nil {
					return err
				}
			}
			if !skipWait {
				if err := a.phase("Waiting for services to become ready", func() (string, error) {
					collected, err := client.WaitForStack(ctx, stack)
					warnings = collected
					if err != nil {
						return "", readinessError(err.Error())
					}
					return "", nil
				}); err != nil {
					return err
				}
				if stack.ZitadelEnabled() {
					if err := a.phase("Exporting the ZITADEL service credential", func() (string, error) {
						if err := client.CaptureZitadelPAT(ctx, stack); err != nil {
							return "", serviceError(err.Error())
						}
						return "", nil
					}); err != nil {
						return err
					}
					if z := stack.Services.Zitadel; len(z.Projects) > 0 || len(z.Users) > 0 {
						if err := a.phase("Provisioning ZITADEL projects, apps and users", func() (string, error) {
							creds, err := client.ProvisionZitadel(ctx, stack)
							if err != nil {
								return "", serviceError(err.Error())
							}
							for _, project := range z.Projects {
								for _, app := range project.Apps {
									if app.EnvFile == "" {
										continue
									}
									if err := writeAppEnv(loaded.Dir, app.EnvFile, creds[app.Name], trust); err != nil {
										return "", serviceError(err.Error())
									}
								}
							}
							return "", nil
						}); err != nil {
							return err
						}
					}
				}
			}
			a.printLocalTLSHint(stack, loaded.Dir)
			return a.printSummary(stack, kubeconfig, warnings)
		},
	}
	cmd.Flags().BoolVar(&skipWait, "skip-wait", false, "apply resources without waiting for readiness")
	return cmd
}

func (a *app) printLocalTLSHint(stack localTLSStack, stackDir string) {
	if !stack.LocalTLSRequired() || a.opts.output != "human" || a.opts.quiet {
		return
	}
	status, err := certs.Inspect(stackDir, stack.LocalTLSDomains())
	if err != nil || !status.CA.Exists || !status.CA.Valid || status.HostTrusted {
		return
	}
	a.step("certs", "local CA is not trusted by this host; run `pyahu certs trust` before using https://*.localhost without warnings")
}

type localTLSStack interface {
	LocalTLSEnabled() bool
	LocalTLSRequired() bool
	LocalTLSDomains() []string
}
