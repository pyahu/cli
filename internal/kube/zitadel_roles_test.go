package kube

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pyahu/cli/pkg/schema"
)

func TestProjectRoleBootstrap(t *testing.T) {
	var added, granted, updated int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProjectID, UserID, OrganizationID, RoleKey string
			RoleKeys                                   []string
			ProjectRoleAssertion                       bool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case projectService + "ListProjects":
			_, _ = fmt.Fprint(w, `{"projects":[{"projectId":"shop"}]}`)
		case projectService + "UpdateProject":
			if !body.ProjectRoleAssertion || body.ProjectID != "shop" {
				t.Error("missing role assertion")
			}
			updated++
		case projectService + "ListProjectRoles":
			_, _ = fmt.Fprint(w, `{"projectRoles":[{"key":"orders.viewer"}]}`)
		case projectService + "AddProjectRole":
			if body.RoleKey != "orders.operator" {
				t.Errorf("unexpected role %s", body.RoleKey)
			}
			added++
		case "/zitadel.authorization.v2.AuthorizationService/CreateAuthorization":
			if body.ProjectID != "shop" || body.UserID != "dev" || body.OrganizationID != "org" || len(body.RoleKeys) != 1 || body.RoleKeys[0] != "orders.viewer" {
				t.Error("wrong role assignment")
			}
			granted++
		default:
			t.Errorf("unexpected call %s", r.URL.Path)
		}
	}))
	defer server.Close()
	api := zitadelAPI{base: server.URL, client: server.Client()}
	project := schema.ZitadelProject{ID: "shop", Roles: []string{"orders.viewer", "orders.operator"}, InitialGrants: map[string][]string{"dev": {"orders.viewer"}}}
	ctx := t.Context()
	if err := api.ensureProject(ctx, "org", "shop", true); err != nil {
		t.Fatal(err)
	}
	if err := api.ensureProjectRoles(ctx, project); err != nil {
		t.Fatal(err)
	}
	saved := map[string][]byte{}
	writes := 0
	for range 2 {
		if err := api.seedGrants(ctx, "org", project, saved, func() error { writes++; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if added != 1 || granted != 1 || writes != 1 || updated != 1 {
		t.Errorf("added %d granted %d saved %d updated %d", added, granted, writes, updated)
	}
}

func TestSeedGrantsHandlesExistingAssignmentsAndRetriesErrors(t *testing.T) {
	for _, code := range []int{http.StatusConflict, http.StatusForbidden} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		api := zitadelAPI{base: server.URL, client: server.Client()}
		saved := map[string][]byte{}
		project := schema.ZitadelProject{ID: "shop", InitialGrants: map[string][]string{"dev": {"orders.viewer"}}}
		err := api.seedGrants(t.Context(), "org", project, saved, func() error { return nil })
		server.Close()
		if (code == http.StatusConflict) != (err == nil && len(saved) == 1) {
			t.Fatalf("status %d: %v", code, err)
		}
		if code == http.StatusForbidden && (err == nil || len(saved) > 0) {
			t.Fatal("failed write should be retryable")
		}
	}
}

func TestProjectOwnerIsScopedAndSeededOnce(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			UserID   string
			Resource map[string]string
			Roles    []string
		}
		if r.URL.Path != "/zitadel.internal_permission.v2.InternalPermissionService/CreateAdministrator" || json.NewDecoder(r.Body).Decode(&body) != nil ||
			body.UserID != "owner" || len(body.Resource) != 1 || body.Resource["projectId"] != "shop" || len(body.Roles) != 1 || body.Roles[0] != "PROJECT_OWNER" {
			t.Error("unexpected administrator request")
		}
		_, _ = fmt.Fprint(w, "{}")
	}))
	defer server.Close()
	api := zitadelAPI{base: server.URL, client: server.Client()}
	project := schema.ZitadelProject{ID: "shop", InitialProjectOwners: []string{"owner"}}
	saved := map[string][]byte{}
	for range 2 {
		if err := api.seedGrants(t.Context(), "org", project, saved, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 || len(saved) != 1 {
		t.Error("up must preserve a later removal in ZITADEL")
	}
}
