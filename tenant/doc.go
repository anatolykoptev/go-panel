// Package tenant provides the tenant-as-scope seam for go-panel.
//
// A tenant is a scope key: a city, a company, a client — whatever column your
// rows carry. city_slug is the first consumer (go-nerv's per-city panels), not
// the shape of the mechanism. Scoping a panel to companies means
// Scope{Column: "p.company_slug"} and a resolver that maps the URL to the
// company slug. The current API carries that key in Tenant.CitySlug; despite
// the field name, ScopeClause compares it with whichever column Scope declares.
//
// Architecture: shared-schema + scope-column multitenancy. One PG instance;
// a scope column on data tables. Matches ARCHITECTURE.md canon
// ("Single instance + city slug", per-tenant-DB rejected as over-engineered).
//
// Tenant is carried in context.Context from request entry. Every handler reads
// tenant.From(ctx). ScopeClause builds the safe WHERE fragment for scoped resources.
//
// Resolver interface abstracts tenant resolution strategy:
//   - PathResolver: /admin/tenant/{slug}/... → slug (matches go-nerv pattern)
//   - SubdomainResolver: spb.piter.now → "spb"
//
// TenantStore (deferred): hard-coded single SPb/RU tenant in foundations.
// DB-backed store is Phase 5 (post-PMF, multi-city).
package tenant
