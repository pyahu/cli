package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

// validateResult is the JSON answer of pyahu validate: what was loaded and, when it is invalid, every error.
type validateResult struct {
	Valid      bool     `json:"valid"`
	Path       string   `json:"path,omitempty"`
	GlobalPath string   `json:"globalPath,omitempty"`
	Stack      string   `json:"stack,omitempty"`
	Services   []string `json:"services,omitempty"`
	Errors     []string `json:"errors,omitempty"`
}

func (a *app) newValidateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check the stack file without starting anything",
		Long: "Load the stack file the way every other command does (the global config, then the project's " +
			"pyahu.yaml) and check it: unknown fields, required fields, names, ports and references. " +
			"Nothing is started and no cluster is needed. Exits 0 when the stack is valid and 2 when it is not.",
		Example: "  pyahu validate\n  pyahu validate --file deploy/pyahu.yaml\n  pyahu validate --no-global-config -o json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.loadStack()
			if err != nil {
				if a.opts.output == "json" {
					if werr := writeJSON(a.opts.out, validateResult{Valid: false, Path: a.opts.file, Errors: splitErrors(err.Error())}); werr != nil {
						return werr
					}
				}
				msg := err.Error()
				if strings.Contains(msg, "field valkey not found") {
					msg += "\nValkey is the service named redis: write services.redis"
				}
				return guidedError(msg + "\nfix the stack file, then run pyahu validate again")
			}
			result := validateResult{
				Valid:      true,
				Path:       loaded.ProjectPath,
				GlobalPath: loaded.GlobalPath,
				Stack:      loaded.Data.Metadata.Name,
				Services:   loaded.Data.EnabledServices(),
			}
			if a.opts.output == "json" {
				return writeJSON(a.opts.out, result)
			}
			a.reportConfig(loaded)
			a.info("%s is valid: stack %s with %s", displayPath(loaded.Path), result.Stack, servicesList(result.Services))
			return nil
		},
	}
}

// splitErrors turns the joined message of Stack.Validate ("a; b; c") into one entry per error.
func splitErrors(msg string) []string {
	if prefix, rest, ok := strings.Cut(msg, "invalid merged stack file: "); ok && prefix == "" {
		msg = rest
	}
	parts := strings.Split(msg, "; ")
	errs := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			errs = append(errs, p)
		}
	}
	return errs
}

func servicesList(services []string) string {
	if len(services) == 0 {
		return "no services"
	}
	return strings.Join(services, ", ")
}
