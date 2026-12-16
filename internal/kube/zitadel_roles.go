package kube

import (
	"context"
	"errors"
	"net/http"

	"github.com/pyahu/cli/pkg/schema"
)

const projectService = "/zitadel.project.v2.ProjectService/"

func alreadyExists(err error) bool {
	var problem *zitadelError
	return errors.As(err, &problem) && problem.status == http.StatusConflict
}

func (a *zitadelAPI) ensureProjectRoles(ctx context.Context, project schema.ZitadelProject) error {
	if len(project.Roles) == 0 {
		return nil
	}
	var list struct {
		Roles []struct {
			Key string `json:"key"`
		} `json:"projectRoles"`
	}
	if err := a.call(ctx, http.MethodPost, projectService+"ListProjectRoles", map[string]string{"projectId": project.ID}, &list); err != nil {
		return err
	}
	present := map[string]bool{}
	for _, role := range list.Roles {
		present[role.Key] = true
	}
	for _, key := range project.Roles {
		if present[key] {
			continue
		}
		err := a.call(ctx, http.MethodPost, projectService+"AddProjectRole", map[string]string{"projectId": project.ID, "roleKey": key, "displayName": key}, nil)
		if err != nil && !alreadyExists(err) {
			return err
		}
	}
	return nil
}

// Remember only that bootstrap was attempted successfully. Never store or
// reconcile a user's permissions; a console revocation must survive "up".
func (a *zitadelAPI) seedGrants(ctx context.Context, org string, project schema.ZitadelProject, saved map[string][]byte, persist func() error) error {
	for _, user := range project.InitialProjectOwners {
		marker := "owner." + org + "." + project.ID + "." + user
		if len(saved[marker]) != 0 {
			continue
		}
		err := a.call(ctx, http.MethodPost, "/zitadel.internal_permission.v2.InternalPermissionService/CreateAdministrator", map[string]any{
			"userId": user, "resource": map[string]string{"projectId": project.ID}, "roles": []string{"PROJECT_OWNER"},
		}, nil)
		if err != nil && !alreadyExists(err) {
			return err
		}
		saved[marker] = []byte("seeded")
		if err := persist(); err != nil {
			return err
		}
	}
	for user, roles := range project.InitialGrants {
		marker := "grant." + org + "." + project.ID + "." + user
		if len(saved[marker]) != 0 {
			continue
		}
		err := a.call(ctx, http.MethodPost, "/zitadel.authorization.v2.AuthorizationService/CreateAuthorization", map[string]any{
			"organizationId": org, "userId": user, "projectId": project.ID, "roleKeys": roles,
		}, nil)
		if err != nil && !alreadyExists(err) {
			return err
		}
		saved[marker] = []byte("seeded")
		if err := persist(); err != nil {
			return err
		}
	}
	return nil
}
