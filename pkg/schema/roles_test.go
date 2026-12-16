package schema

import "testing"

func TestZitadelRoles(t *testing.T) {
	valid := func() ZitadelService {
		return ZitadelService{
			Users:    []ZitadelUser{{Username: "dev", Email: "dev@example.org", Password: "local"}},
			Projects: []ZitadelProject{{ID: "shop", Roles: []string{"orders.viewer"}, InitialGrants: map[string][]string{"dev": {"orders.viewer"}}}},
		}
	}
	z := valid()
	if errs := validateZitadelEntities(&z); len(errs) != 0 {
		t.Fatal(errs)
	}
	for name, mutate := range map[string]func(*ZitadelProject){
		"duplicate":       func(p *ZitadelProject) { p.Roles = append(p.Roles, p.Roles...) },
		"invalid key":     func(p *ZitadelProject) { p.Roles = append(p.Roles, "bad role") },
		"unknown owner":   func(p *ZitadelProject) { p.InitialProjectOwners = []string{"guest"} },
		"repeated owner":  func(p *ZitadelProject) { p.InitialProjectOwners = []string{"dev", "dev"} },
		"unknown user":    func(p *ZitadelProject) { p.InitialGrants["guest"] = p.Roles },
		"unknown role":    func(p *ZitadelProject) { p.InitialGrants["dev"] = []string{"billing.operator"} },
		"empty grant":     func(p *ZitadelProject) { p.InitialGrants["dev"] = nil },
		"duplicate grant": func(p *ZitadelProject) { p.InitialGrants["dev"] = append(p.Roles, p.Roles...) },
	} {
		t.Run(name, func(t *testing.T) {
			z := valid()
			mutate(&z.Projects[0])
			if len(validateZitadelEntities(&z)) == 0 {
				t.Error("expected invalid stack")
			}
		})
	}
}
