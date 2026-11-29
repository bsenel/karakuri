package config

import "testing"

// Phase 39 step 5: an instance of a slot the software pack uses may hold
// `tenants`, a map from tenant ID to options that replace the instance's for
// that tenant. A `*_env` reference inside a tenant's options is resolved at
// load like the instance's own, and the instance's own keys keep working.

const tenantsYAML = `tools:
  versioncontrol:
    default: forge
    instances:
      forge:
        type: github
        token_env: FORGE_TOKEN
        tenants:
          acme:
            token_env: ACME_FORGE_TOKEN
            owner: acme-org
          globex:
            owner: globex-org
  observability:
    default: prom
    instances:
      prom:
        type: prometheus
        url: http://prometheus.test
        bearer_token_env: PROM_TOKEN
        tenants:
          acme:
            bearer_token_env: ACME_PROM_TOKEN
`

// tenantOptions is the options a tenant holds in inst, as YAML decodes them.
func tenantOptions(t *testing.T, inst InstanceConfig, tenant string) map[string]any {
	t.Helper()
	tenants, ok := inst.Options["tenants"].(map[string]any)
	if !ok {
		t.Fatalf("tenants = %#v (%T), want a map from tenant ID to options", inst.Options["tenants"], inst.Options["tenants"])
	}
	opts, ok := tenants[tenant].(map[string]any)
	if !ok {
		t.Fatalf("tenants[%q] = %#v (%T), want that tenant's options", tenant, tenants[tenant], tenants[tenant])
	}
	return opts
}

func TestLoad_TenantEnvRefsInsideAnInstanceAreResolved(t *testing.T) {
	t.Setenv("FORGE_TOKEN", "forge-own-token")
	t.Setenv("ACME_FORGE_TOKEN", "acme-forge-token")
	t.Setenv("PROM_TOKEN", "prom-own-token")
	t.Setenv("ACME_PROM_TOKEN", "acme-prom-token")
	cfg := loadYAML(t, tenantsYAML)

	acme := tenantOptions(t, cfg.Tools.VersionControl.Instances["forge"], "acme")
	if got := acme["token"]; got != "acme-forge-token" {
		t.Errorf("versioncontrol tenant acme token = %#v, want the value of ACME_FORGE_TOKEN", got)
	}
	if got := acme["owner"]; got != "acme-org" {
		t.Errorf("versioncontrol tenant acme owner = %#v, want it kept as written", got)
	}

	promAcme := tenantOptions(t, cfg.Tools.Observability.Instances["prom"], "acme")
	if got := promAcme["bearer_token"]; got != "acme-prom-token" {
		t.Errorf("observability tenant acme bearer_token = %#v, want the value of ACME_PROM_TOKEN", got)
	}
}

// A tenant that references nothing is given no secret by the walk: the
// instance's own token is not copied into it.
func TestLoad_ATenantWithoutAnEnvRefGetsNoSecret(t *testing.T) {
	t.Setenv("FORGE_TOKEN", "forge-own-token")
	cfg := loadYAML(t, tenantsYAML)

	globex := tenantOptions(t, cfg.Tools.VersionControl.Instances["forge"], "globex")
	if got, ok := globex["token"]; ok {
		t.Errorf("versioncontrol tenant globex token = %#v, want none: a tenant never inherits the instance's secret", got)
	}
}

// The instance's own top-level references resolve as they did before tenants
// existed, next to a tenants map.
func TestLoad_TopLevelEnvRefsBesideTenantsAreUnchanged(t *testing.T) {
	t.Setenv("FORGE_TOKEN", "forge-own-token")
	t.Setenv("PROM_TOKEN", "prom-own-token")
	cfg := loadYAML(t, tenantsYAML)

	if got := cfg.Tools.VersionControl.Instances["forge"].OptString("token"); got != "forge-own-token" {
		t.Errorf("versioncontrol forge token = %q, want the value of FORGE_TOKEN", got)
	}
	prom := cfg.Tools.Observability.Instances["prom"]
	if got := prom.OptString("bearer_token"); got != "prom-own-token" {
		t.Errorf("observability prom bearer_token = %q, want the value of PROM_TOKEN", got)
	}
	if got := prom.OptString("url"); got != "http://prometheus.test" {
		t.Errorf("observability prom url = %q, want it kept as written", got)
	}
}

// An env var that is unset leaves the tenant's bare key absent, as it does for
// the instance's own references.
func TestLoad_AnUnsetTenantEnvRefLeavesNoKey(t *testing.T) {
	t.Setenv("ACME_FORGE_TOKEN", "")
	cfg := loadYAML(t, tenantsYAML)

	acme := tenantOptions(t, cfg.Tools.VersionControl.Instances["forge"], "acme")
	if got, ok := acme["token"]; ok {
		t.Errorf("versioncontrol tenant acme token = %#v, want none while ACME_FORGE_TOKEN is unset", got)
	}
}
