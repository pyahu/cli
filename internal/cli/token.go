package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pyahu/cli/pkg/schema"
)

func (a *app) newTokenCmd() *cobra.Command {
	var appName, username string
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Print an access token for a user of the stack file",
		Long: "Signs a user declared under services.zitadel.users in to an app declared under\n" +
			"services.zitadel.projects, without a browser, and prints the access token, so\n" +
			"`curl -H \"Authorization: Bearer $(pyahu token)\"` reaches a service the way the\n" +
			"frontend does. --app and --user can be left out when the file declares one.",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, client, err := a.backupRestoreClient(cmd.Context())
			if err != nil {
				return err
			}
			stack := loaded.Data
			if !stack.ZitadelEnabled() {
				return usageError("services.zitadel is not enabled")
			}
			app, err := pickApp(stack.Services.Zitadel, appName)
			if err != nil {
				return err
			}
			user, err := pickUser(stack.Services.Zitadel, username)
			if err != nil {
				return err
			}
			token, err := client.ZitadelToken(cmd.Context(), stack, app, user)
			if err != nil {
				return serviceError(err.Error())
			}
			if a.opts.output == "json" {
				return writeJSON(a.opts.out, map[string]any{"app": app, "user": user.Username, "accessToken": token})
			}
			_, err = fmt.Fprintln(a.opts.out, token)
			return err
		},
	}
	cmd.Flags().StringVar(&appName, "app", "", "app under services.zitadel.projects")
	cmd.Flags().StringVar(&username, "user", "", "user under services.zitadel.users")
	return cmd
}

func pickApp(z *schema.ZitadelService, name string) (string, error) {
	var names []string
	for _, project := range z.Projects {
		for _, app := range project.Apps {
			if app.Name == name {
				return name, nil
			}
			names = append(names, app.Name)
		}
	}
	if name == "" && len(names) == 1 {
		return names[0], nil
	}
	if len(names) == 0 {
		return "", usageError("services.zitadel.projects declares no app")
	}
	return "", usageError("choose an app with --app: " + strings.Join(names, ", "))
}

func pickUser(z *schema.ZitadelService, name string) (schema.ZitadelUser, error) {
	var names []string
	for _, user := range z.Users {
		if user.Username == name {
			return user, nil
		}
		names = append(names, user.Username)
	}
	if name == "" && len(z.Users) == 1 {
		return z.Users[0], nil
	}
	if len(names) == 0 {
		return schema.ZitadelUser{}, usageError("services.zitadel.users declares no user")
	}
	return schema.ZitadelUser{}, usageError("choose a user with --user: " + strings.Join(names, ", "))
}
