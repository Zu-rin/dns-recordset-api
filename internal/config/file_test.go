package config

import "testing"

func TestParseAPIFile(t *testing.T) {
	valid := `
admin_tenants:
  - id: 00000000-0000-7000-8000-000000000001
    name: admin
    description: Super Admin
`
	cfg, err := ParseAPIFile([]byte(valid))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.AdminTenants) != 1 || cfg.AdminTenants[0].Name != "admin" {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	invalid := map[string]string{
		"bad id":       "admin_tenants:\n  - id: abc\n    name: admin\n",
		"missing name": "admin_tenants:\n  - id: 00000000-0000-7000-8000-000000000001\n",
		"duplicate id": "admin_tenants:\n  - id: 00000000-0000-7000-8000-000000000001\n    name: a\n  - id: 00000000-0000-7000-8000-000000000001\n    name: b\n",
		"unknown key":  "admin_tenant:\n  - id: 00000000-0000-7000-8000-000000000001\n    name: a\n",
	}
	for name, data := range invalid {
		if _, err := ParseAPIFile([]byte(data)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
