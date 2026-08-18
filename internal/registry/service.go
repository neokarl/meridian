// Package registry is the platform's service catalog: it installs, validates,
// enables and refreshes the manifests that describe every service running on
// the platform, built-in or third-party.
//
// The manifest is the contract, and this package is where it is admitted.
// Validation is two layers: structural, against the generated JSON Schema
// (internal/framework), and semantic — required fields non-empty, the declared
// platformVersion satisfied, the API catalog well-formed. A manifest that fails
// either is not installed, so a service cannot be half-registered.
//
// Everything else reads from here. The gateway resolves a service id to a
// backend, navigation derives the menu from enabled services, and the frontend
// loads a plugin by the entry its manifest advertises.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/neokarl/sdk-go/contracts"
	platerr "github.com/neokarl/sdk-go/errors"
	"github.com/neokarl/sdk-go/events"
	"platform/internal/audit"
	"platform/internal/framework"
)

// Service is the business surface for service lifecycle management (the
// registry of installed services). Handlers are intentionally thin — all
// rules live here per BACKEND.md ("Business logic belongs in services").
// AuthzProvisioner writes a service's declared authz model into the PDP on
// install. Optional (nil when no IdP is configured).
type AuthzProvisioner interface {
	ProvisionAuthz(ctx context.Context, serviceID string, authz *contracts.ServiceAuthz) error
}

type Service struct {
	store           Store
	audit           audit.Logger
	events          events.Publisher
	platformVersion string
	provisioner     AuthzProvisioner
	// builtins are the platform's own services (user/tenant/audit): always
	// present, never persisted. They are merged into the discovery catalog
	// (ListEnabled) so peers can resolve their gRPC address, but they are NOT in
	// the installed-services store — so List (the admin Services page) never
	// shows them and they can't be installed/disabled/uninstalled.
	builtins []contracts.ServiceManifest
}

func NewService(store Store, audit audit.Logger, broker events.Publisher, platformVersion string, builtins []contracts.ServiceManifest, provisioner AuthzProvisioner) *Service {
	return &Service{
		store:           store,
		audit:           audit,
		events:          broker,
		platformVersion: platformVersion,
		builtins:        builtins,
		provisioner:     provisioner,
	}
}

// New builds the registry service backed by a Postgres store, wiring the audit
// logger and event broker it depends on. Construction is the service's own
// responsibility; the composition root just supplies the dependencies. builtins
// are the platform's always-present, never-persisted services.
func New(db *gorm.DB, audit audit.Logger, broker events.Publisher, platformVersion string, builtins []contracts.ServiceManifest, provisioner AuthzProvisioner) (*Service, error) {
	store, err := NewPostgresStore(db)
	if err != nil {
		return nil, err
	}
	return NewService(store, audit, broker, platformVersion, builtins, provisioner), nil
}

// isBuiltin reports whether id belongs to a built-in platform service.
func (s *Service) isBuiltin(id string) bool {
	for _, b := range s.builtins {
		if b.ID == id {
			return true
		}
	}
	return false
}

// Seed pre-populates the registry. Used by main.go to install the bundled
// List returns the installed (persisted) service records for a tenant. Built-in
// platform services are intentionally NOT included — they aren't installed
// records, so the admin Services page (which reads this) never shows them.
func (s *Service) List(ctx context.Context, tenantID string) ([]contracts.ServiceRecord, error) {
	return s.store.List(ctx, tenantID)
}

// ListEnabled returns the manifests of enabled services for the given tenant —
// the discovery catalog consumed by peers (gRPC address resolution) and the
// frontend federation loader. The always-present built-in services are merged
// in here (they aren't persisted), so discovery sees them even though List does
// not.
func (s *Service) ListEnabled(ctx context.Context, tenantID string) (contracts.ManifestRegistry, error) {
	records, err := s.store.List(ctx, tenantID)
	if err != nil {
		return contracts.ManifestRegistry{}, err
	}
	out := contracts.ManifestRegistry{Services: make([]contracts.ServiceManifest, 0, len(records)+len(s.builtins))}
	out.Services = append(out.Services, s.builtins...)
	for _, r := range records {
		if !r.Enabled || r.Stage == contracts.StageFailed {
			continue
		}
		if s.isBuiltin(r.Manifest.ID) {
			continue // defensive: never let a persisted row shadow a built-in
		}
		out.Services = append(out.Services, r.Manifest)
	}
	return out, nil
}

// BackendURL resolves an enabled service's REST base URL (apiBaseUrl) for the
// gateway to proxy to. It uses the discovery view (ListEnabled), so built-ins
// and the enabled/stage filter are honored — an unknown, disabled, or
// backend-less (pure-UI) service returns ("", false).
func (s *Service) BackendURL(ctx context.Context, tenantID, id string) (string, bool) {
	reg, err := s.ListEnabled(ctx, tenantID)
	if err != nil {
		return "", false
	}
	for _, m := range reg.Services {
		if m.ID == id {
			return m.APIBaseURL, m.APIBaseURL != ""
		}
	}
	return "", false
}

func (s *Service) Get(ctx context.Context, tenantID, id string) (*contracts.ServiceRecord, error) {
	rec, err := s.store.Get(ctx, tenantID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, platerr.New(platerr.CodeNotFound, "service not found").WithDetail("id", id)
		}
		return nil, platerr.Wrap(err, platerr.CodeInternal, "store get failed")
	}
	return rec, nil
}

// Install validates a manifest and writes the record. Stage is set to
// "validated" or "failed" based on validation outcome.
func (s *Service) Install(ctx context.Context, tenantID string, manifest contracts.ServiceManifest) (*contracts.ServiceRecord, error) {
	if s.isBuiltin(manifest.ID) {
		s.audit.Record(ctx, "service.install", manifest.ID, "deny",
			map[string]any{"reason": "reserved built-in id"})
		return nil, platerr.New(platerr.CodeBadRequest,
			"service id is reserved by a built-in platform service").WithDetail("id", manifest.ID)
	}
	if err := s.validate(manifest); err != nil {
		s.audit.Record(ctx, "service.install", manifest.ID, "deny",
			map[string]any{"reason": err.Error()})
		return nil, err
	}
	// Provision the service's authz into the PDP before persisting — a service
	// that can't have its roles/permissions created should not be registered.
	if s.provisioner != nil && manifest.Authz != nil {
		if err := s.provisioner.ProvisionAuthz(ctx, manifest.ID, manifest.Authz); err != nil {
			s.audit.Record(ctx, "service.install", manifest.ID, "deny",
				map[string]any{"reason": "authz provisioning failed: " + err.Error()})
			return nil, platerr.Wrap(err, platerr.CodeInternal, "authz provisioning failed")
		}
	}
	rec := contracts.ServiceRecord{
		Manifest:    manifest,
		Stage:       contracts.StageEnabled,
		Enabled:     true,
		TenantID:    tenantID,
		InstalledAt: time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if err := s.store.Upsert(ctx, rec); err != nil {
		return nil, platerr.Wrap(err, platerr.CodeInternal, "store upsert failed")
	}
	s.audit.Record(ctx, "service.install", manifest.ID, "ok",
		map[string]any{"version": manifest.Version})
	_ = s.events.Publish(ctx, events.Event{
		Name:     "service.installed",
		Source:   "platform",
		TenantID: tenantID,
		Payload:  map[string]any{"serviceId": manifest.ID, "version": manifest.Version},
	})
	return &rec, nil
}

// RefreshResult reports the outcome of re-pulling a service's live manifest:
// the updated record plus which operation ids appeared/disappeared, so the UI
// can tell the admin what changed ("web-tools: +2 APIs").
type RefreshResult struct {
	Record      contracts.ServiceRecord `json:"record"`
	AddedAPIs   []string                `json:"addedApis"`
	RemovedAPIs []string                `json:"removedApis"`
}

// Refresh re-fetches a service's live manifest from its own backend
// (`${apiBaseUrl}/service.manifest.json`) and re-applies it through the same
// validate → provision → persist path as Install, preserving the enabled/stage
// lifecycle. This is how newly-added operations/routes on a running plugin get
// picked up without re-running the Install wizard. The manifest is never wiped
// on failure — a fetch/validate error is recorded in LastError and the existing
// (working) manifest is kept.
func (s *Service) Refresh(ctx context.Context, tenantID, id string) (*RefreshResult, error) {
	if s.isBuiltin(id) {
		return nil, platerr.New(platerr.CodeBadRequest, "built-in services cannot be refreshed").WithDetail("id", id)
	}
	rec, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(rec.Manifest.APIBaseURL, "/")
	if base == "" {
		return nil, platerr.New(platerr.CodeBadRequest, "service has no apiBaseUrl to refresh from").WithDetail("id", id)
	}

	fresh, ferr := fetchManifest(ctx, base+"/service.manifest.json")
	if ferr == nil && fresh.ID != id {
		ferr = platerr.New(platerr.CodeBadRequest, "fetched manifest id does not match the installed service").
			WithDetail("expected", id).WithDetail("got", fresh.ID)
	}
	if ferr == nil {
		ferr = s.validate(*fresh)
	}
	if ferr != nil {
		// Keep the existing manifest; just record the failure so it surfaces in
		// the admin table's ERROR column.
		rec.LastError = ferr.Error()
		rec.UpdatedAt = time.Now().UTC()
		_ = s.store.Upsert(ctx, *rec)
		s.audit.Record(ctx, "service.refresh", id, "deny", map[string]any{"reason": ferr.Error()})
		return nil, ferr
	}

	// Provision any authz the (possibly updated) manifest declares — idempotent.
	if s.provisioner != nil && fresh.Authz != nil {
		if err := s.provisioner.ProvisionAuthz(ctx, id, fresh.Authz); err != nil {
			return nil, platerr.Wrap(err, platerr.CodeInternal, "authz provisioning failed")
		}
	}

	added, removed := diffAPIs(rec.Manifest.APIs, fresh.APIs)
	rec.Manifest = *fresh
	rec.LastError = ""
	rec.UpdatedAt = time.Now().UTC()
	if err := s.store.Upsert(ctx, *rec); err != nil {
		return nil, platerr.Wrap(err, platerr.CodeInternal, "store upsert failed")
	}
	s.audit.Record(ctx, "service.refresh", id, "ok",
		map[string]any{"version": fresh.Version, "added": added, "removed": removed})
	_ = s.events.Publish(ctx, events.Event{
		Name:     "service.refreshed",
		Source:   "platform",
		TenantID: tenantID,
		Payload:  map[string]any{"serviceId": id, "version": fresh.Version},
	})
	return &RefreshResult{Record: *rec, AddedAPIs: added, RemovedAPIs: removed}, nil
}

func (s *Service) SetEnabled(ctx context.Context, tenantID, id string, enabled bool) (*contracts.ServiceRecord, error) {
	rec, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	rec.Enabled = enabled
	if enabled {
		rec.Stage = contracts.StageEnabled
	} else {
		rec.Stage = contracts.StageDisabled
	}
	rec.UpdatedAt = time.Now().UTC()
	if err := s.store.Upsert(ctx, *rec); err != nil {
		return nil, platerr.Wrap(err, platerr.CodeInternal, "store upsert failed")
	}
	action := "service.disable"
	eventName := "service.disabled"
	if enabled {
		action = "service.enable"
		eventName = "service.enabled"
	}
	s.audit.Record(ctx, action, id, "ok", nil)
	_ = s.events.Publish(ctx, events.Event{
		Name: eventName, Source: "platform", TenantID: tenantID,
		Payload: map[string]any{"serviceId": id},
	})
	return rec, nil
}

func (s *Service) Uninstall(ctx context.Context, tenantID, id string) error {
	if err := s.store.Delete(ctx, tenantID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return platerr.New(platerr.CodeNotFound, "service not found").WithDetail("id", id)
		}
		return platerr.Wrap(err, platerr.CodeInternal, "store delete failed")
	}
	s.audit.Record(ctx, "service.uninstall", id, "ok", nil)
	_ = s.events.Publish(ctx, events.Event{
		Name: "service.uninstalled", Source: "platform", TenantID: tenantID,
		Payload: map[string]any{"serviceId": id},
	})
	return nil
}

// validate enforces the manifest contract before persisting.
//
// Two layers:
//   - structural: the generated JSON Schema (framework.ValidateManifest) —
//     types, enums, required-key presence
//   - semantic: required-non-empty, platformVersion satisfaction, conditional
//     entry, and api-catalog shape (below)
//
// Both are surfaced as rules in the framework descriptor (contracts.Rules()).
func (s *Service) validate(m contracts.ServiceManifest) error {
	// Structural gate: validate against the generated JSON Schema (the same
	// schema published at /manifest.schema.json). Semantic rules below.
	if err := framework.ValidateManifest(m); err != nil {
		return platerr.New(platerr.CodeBadRequest, "manifest fails schema").
			WithDetail("error", err.Error())
	}
	missing := []string{}
	if m.ID == "" {
		missing = append(missing, "id")
	}
	if m.Name == "" {
		missing = append(missing, "name")
	}
	if m.Version == "" {
		missing = append(missing, "version")
	}
	if m.PlatformVersion == "" {
		missing = append(missing, "platformVersion")
	}
	// API-only services (no frontend remote) legitimately have no entry; they
	// expose an apiBaseUrl and/or grpcAddress instead. Entry is required only
	// for UI-bearing services (ui/hybrid, or the historical untyped default).
	if m.Entry == "" && m.Type != contracts.ServiceTypeAPI {
		missing = append(missing, "entry")
	}
	if len(missing) > 0 {
		return platerr.New(platerr.CodeBadRequest, "missing required manifest fields").
			WithDetail("fields", missing)
	}
	if !satisfiesCaret(s.platformVersion, m.PlatformVersion) {
		return platerr.New(platerr.CodeBadRequest, "incompatible platformVersion").
			WithDetail("required", m.PlatformVersion).
			WithDetail("running", s.platformVersion)
	}
	if err := validateAPIs(m); err != nil {
		return err
	}
	return nil
}

// validateAPIs enforces shape rules on the operation catalog so the
// service registry can rely on them: ids unique within the service,
// HTTP methods from the allowed set, path templates rooted at "/".
// A nonblank `apiBaseUrl` is required as soon as any operation exists;
// without it the registry can't construct a callable URL.
func validateAPIs(m contracts.ServiceManifest) error {
	if len(m.APIs) == 0 {
		return nil
	}
	if m.APIBaseURL == "" {
		return platerr.New(platerr.CodeBadRequest, "apiBaseUrl required when apis are declared")
	}
	seen := map[string]struct{}{}
	for i, op := range m.APIs {
		if op.ID == "" {
			return platerr.New(platerr.CodeBadRequest, "api missing id").
				WithDetail("index", i)
		}
		if _, dup := seen[op.ID]; dup {
			return platerr.New(platerr.CodeBadRequest, "duplicate api id").
				WithDetail("id", op.ID)
		}
		seen[op.ID] = struct{}{}
		switch op.Method {
		case "GET", "POST", "PATCH", "PUT", "DELETE":
		default:
			return platerr.New(platerr.CodeBadRequest, "api method must be one of GET/POST/PATCH/PUT/DELETE").
				WithDetail("id", op.ID).
				WithDetail("method", op.Method)
		}
		if op.Path == "" || op.Path[0] != '/' {
			return platerr.New(platerr.CodeBadRequest, "api path must start with /").
				WithDetail("id", op.ID).
				WithDetail("path", op.Path)
		}
	}
	return nil
}

// fetchManifest GETs a service's live manifest from its own backend. Bounded by
// a short timeout and the caller's context; a non-2xx or unparseable body is an
// error so Refresh can record it without touching the stored manifest.
func fetchManifest(ctx context.Context, url string) (*contracts.ServiceManifest, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, platerr.Wrap(err, platerr.CodeBadRequest, "invalid manifest url")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, platerr.Wrap(err, platerr.CodeBadRequest, "could not reach service to refresh its manifest").
			WithDetail("url", url)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, platerr.New(platerr.CodeBadRequest,
			fmt.Sprintf("service returned %d fetching its manifest", res.StatusCode)).WithDetail("url", url)
	}
	var m contracts.ServiceManifest
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, platerr.Wrap(err, platerr.CodeBadRequest, "service manifest is not valid JSON").
			WithDetail("url", url)
	}
	return &m, nil
}

// diffAPIs returns the operation ids added and removed between two api catalogs.
// Both slices are always non-nil (JSON `[]`, never `null`) so browser callers
// can index them without a null guard.
func diffAPIs(old, fresh []contracts.APISpec) (added, removed []string) {
	added, removed = []string{}, []string{}
	oldIDs := map[string]struct{}{}
	for _, a := range old {
		oldIDs[a.ID] = struct{}{}
	}
	freshIDs := map[string]struct{}{}
	for _, a := range fresh {
		freshIDs[a.ID] = struct{}{}
		if _, ok := oldIDs[a.ID]; !ok {
			added = append(added, a.ID)
		}
	}
	for id := range oldIDs {
		if _, ok := freshIDs[id]; !ok {
			removed = append(removed, id)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

// satisfiesCaret mirrors the shell's federation loader's tiny semver checker — only
// caret ranges (^MAJOR.MINOR.PATCH) and exact matches.
func satisfiesCaret(actual, want string) bool {
	if want == actual {
		return true
	}
	if !strings.HasPrefix(want, "^") {
		return false
	}
	a := splitVersion(actual)
	r := splitVersion(want[1:])
	if a[0] != r[0] {
		return false
	}
	if a[1] < r[1] {
		return false
	}
	if a[1] == r[1] && a[2] < r[2] {
		return false
	}
	return true
}

func splitVersion(v string) [3]int {
	out := [3]int{}
	for i, part := range strings.SplitN(v, ".", 3) {
		n := 0
		for _, c := range part {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
		out[i] = n
	}
	return out
}
