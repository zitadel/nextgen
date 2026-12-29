package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestProjectIsCreatedInItsResidency creates a project in the cell its
// configuration names, and one on a server without cells, which is asked for
// none. The state holds what the server took, now and after a refresh,
// whatever cell the id names.
func TestProjectIsCreatedInItsResidency(t *testing.T) {
	for _, tt := range []struct{ name, residency, id, target string }{
		{name: "in a cell", residency: "us1", id: "proj_us1_01M9A4M28BGASK74HRPCH1KEW2", target: "/api/v1/projects?residency=us1"},
		{name: "in a cell called local", residency: "local", id: "proj_local_01M9A4M28BGASK74HRPCH1KEW2", target: "/api/v1/projects?residency=local"},
		{name: "without cells", id: "proj_local_01M9A4M28BGASK74HRPCH1KEW2", target: "/api/v1/projects"},
		{name: "without cells, on a server with a cell ID", id: "proj_eu1_01M9A4M28BGASK74HRPCH1KEW2", target: "/api/v1/projects"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			project := `"id":"` + tt.id + `","name":"Acme","origins":[],"created_at":"2026-12-22T08:00:00Z"`
			var creates []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				answer := func(status int, body string) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)
					_, _ = w.Write([]byte(body))
				}
				switch {
				case r.Method != http.MethodPost && strings.HasSuffix(r.URL.Path, "/projects/"+tt.id):
					answer(http.StatusOK, `{`+project+`,"updated_at":"2026-12-22T08:00:00Z"}`)
				case r.Method == http.MethodPost:
					creates = append(creates, r.URL.RequestURI())
					answer(http.StatusCreated, `{`+project+`,"project_secret":"secret","preview_secret":"preview","claimed":true}`)
				default:
					// Whose the token is: a person's, that may not read who.
					answer(http.StatusForbidden, `{"code":"auth.scope_insufficient","message":"the token lacks user.read"}`)
				}
			}))
			t.Cleanup(server.Close)
			config := map[string]any{"name": "Acme"}
			if tt.residency != "" {
				config["residency"] = tt.residency
			}

			provider := newProjectProvider(t, server.URL, "header.payload.signature")
			applied := provider.apply(t, nil, config)
			refreshed := provider.refresh(t, applied)
			config["seed_defaults"] = false // a change, so that the plan has to know the rest
			updated := provider.apply(t, refreshed, config)
			for step, state := range map[string]*tfprotov6.DynamicValue{"apply": applied, "refresh": refreshed, "update": updated} {
				if got := provider.texts(t, state); got["id"] != tt.id || got["residency"] != tt.residency {
					t.Errorf("after %s the state holds %v, want %s in %q", step, got, tt.id, tt.residency)
				}
			}
			if !slices.Equal(creates, []string{tt.target}) {
				t.Errorf("created at %q, want once at %q", creates, tt.target)
			}
		})
	}
}

// TestImportedProjectHasTheResidencyOfItsServer imports a project: its
// residency is the one the server answers, whether or not a cell takes new
// projects, which nothing asks. A plan that names the same one then keeps the
// project.
func TestImportedProjectHasTheResidencyOfItsServer(t *testing.T) {
	for _, tt := range []struct{ name, id, residency string }{
		{name: "in a cell", id: "proj_us1_01M9A4M28BGASK74HRPCH1KEW2", residency: "us1"},
		{name: "in a cell called local", id: "proj_local_01M9A4M28BGASK74HRPCH1KEW2", residency: "local"},
		{name: "without cells, on a server with a cell ID", id: "proj_eu1_01M9A4M28BGASK74HRPCH1KEW2"},
		{name: "from before cells", id: "proj_01M9A4M28BGASK74HRPCH1KEW2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			project := `{"id":"` + tt.id + `","name":"Acme","origins":[],"created_at":"2026-12-22T08:00:00Z","updated_at":"2026-12-22T08:00:00Z"`
			config := map[string]any{"name": "Acme", "seed_defaults": true}
			if tt.residency != "" {
				project += `,"residency":"` + tt.residency + `"`
				config["residency"] = tt.residency
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/projects/"+tt.id):
					_, _ = w.Write([]byte(project + `}`))
				case strings.HasSuffix(r.URL.Path, "/platform/residencies"):
					// Every cell is draining.
					_, _ = w.Write([]byte(`{"residencies":[]}`))
				default:
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte(`{"code":"auth.scope_insufficient","message":"the token lacks user.read"}`))
				}
			}))
			t.Cleanup(server.Close)

			provider := newProjectProvider(t, server.URL, "header.payload.signature")
			imported := provider.refresh(t, provider.importState(t, tt.id))
			if got := provider.texts(t, imported); got["name"] != "Acme" || got["residency"] != tt.residency {
				t.Errorf("imported %v, want it in %q", got, tt.residency)
			}
			if replaced := provider.plan(t, imported, config).RequiresReplace; len(replaced) != 0 {
				t.Errorf("a plan that matches the import replaces the project for %v", replaced)
			}
			if tt.residency != "" {
				config["residency"] = "ap1"
				if replaced := provider.plan(t, imported, config).RequiresReplace; len(replaced) != 1 {
					t.Errorf("a plan for another cell replaces the project for %v, want its residency", replaced)
				}
			}
		})
	}
}

// TestProjectResidencyIsACellID refuses a residency no cell can have before a
// project is created without it, and takes one the configuration leaves out.
func TestProjectResidencyIsACellID(t *testing.T) {
	for _, tt := range []struct {
		name      string
		residency any
		refused   bool
	}{
		{name: "a cell", residency: "us1"},
		{name: "left out", residency: nil},
		{name: "known only on apply", residency: tftypes.UnknownValue},
		{name: "empty", residency: "", refused: true},
		{name: "a region's name", residency: "us-east4", refused: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			server, err := providerserver.NewProtocol6WithError(New("test")())()
			if err != nil {
				t.Fatal(err)
			}
			schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
			if err != nil {
				t.Fatal(err)
			}
			config := objectOf(t, schemas.ResourceSchemas["zitadel_project"], map[string]any{"name": "Acme", "residency": tt.residency})

			validated, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{
				TypeName: "zitadel_project", Config: config,
			})
			if err != nil {
				t.Fatal(err)
			}

			var refused []string
			for _, d := range validated.Diagnostics {
				refused = append(refused, d.Attribute.String())
			}
			var want []string
			if tt.refused {
				want = []string{tftypes.NewAttributePath().WithAttributeName("residency").String()}
			}
			if !slices.Equal(refused, want) {
				t.Errorf("refused %q, want %q", refused, want)
			}
		})
	}
}

// objectOf is a value of schema with attrs set, and null for the rest.
func objectOf(t *testing.T, schema *tfprotov6.Schema, attrs map[string]any) *tfprotov6.DynamicValue {
	t.Helper()
	typ := schema.ValueType().(tftypes.Object)
	values := map[string]tftypes.Value{}
	for attr, attrType := range typ.AttributeTypes {
		values[attr] = tftypes.NewValue(attrType, attrs[attr])
	}
	dynamic, err := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, values))
	if err != nil {
		t.Fatal(err)
	}
	return &dynamic
}

// projectProvider is the provider's own server, configured, for what
// Terraform does with a zitadel_project.
type projectProvider struct {
	server tfprotov6.ProviderServer
	schema *tfprotov6.Schema
}

func newProjectProvider(t *testing.T, url, token string) projectProvider {
	t.Helper()
	ctx := context.Background()
	server, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	configured, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{
		Config: objectOf(t, schemas.Provider, map[string]any{"url": url, "token": token}),
	})
	if err != nil {
		t.Fatal(err)
	}
	failOnErrors(t, configured.Diagnostics)
	return projectProvider{server: server, schema: schemas.ResourceSchemas["zitadel_project"]}
}

func failOnErrors(t *testing.T, diagnostics []*tfprotov6.Diagnostic) {
	t.Helper()
	for _, d := range diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("%s: %s", d.Summary, d.Detail)
		}
	}
}

// apply makes the project of prior one of attributes as Terraform's apply
// does, or creates it when prior is nil, and returns the state it leaves.
func (p projectProvider) apply(t *testing.T, prior *tfprotov6.DynamicValue, attributes map[string]any) *tfprotov6.DynamicValue {
	t.Helper()
	ctx := context.Background()
	typ := p.schema.ValueType()
	if prior == nil {
		none, err := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, nil))
		if err != nil {
			t.Fatal(err)
		}
		prior = &none
	}
	config := objectOf(t, p.schema, attributes)
	planned := p.plan(t, prior, attributes)
	applied, err := p.server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName: "zitadel_project", PriorState: prior, PlannedState: planned.PlannedState, Config: config,
	})
	if err != nil {
		t.Fatal(err)
	}
	failOnErrors(t, applied.Diagnostics)
	return applied.NewState
}

// plan is Terraform's plan to make the project of prior one of attributes.
func (p projectProvider) plan(t *testing.T, prior *tfprotov6.DynamicValue, attributes map[string]any) *tfprotov6.PlanResourceChangeResponse {
	t.Helper()
	config := objectOf(t, p.schema, attributes)
	planned, err := p.server.PlanResourceChange(context.Background(), &tfprotov6.PlanResourceChangeRequest{
		TypeName: "zitadel_project", PriorState: prior, ProposedNewState: config, Config: config,
	})
	if err != nil {
		t.Fatal(err)
	}
	failOnErrors(t, planned.Diagnostics)
	return planned
}

// refresh reads the project of state again.
func (p projectProvider) refresh(t *testing.T, state *tfprotov6.DynamicValue) *tfprotov6.DynamicValue {
	t.Helper()
	read, err := p.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{TypeName: "zitadel_project", CurrentState: state})
	if err != nil {
		t.Fatal(err)
	}
	failOnErrors(t, read.Diagnostics)
	return read.NewState
}

// importState is the state an import of the project id starts from.
func (p projectProvider) importState(t *testing.T, id string) *tfprotov6.DynamicValue {
	t.Helper()
	imported, err := p.server.ImportResourceState(context.Background(), &tfprotov6.ImportResourceStateRequest{TypeName: "zitadel_project", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	failOnErrors(t, imported.Diagnostics)
	return imported.ImportedResources[0].State
}

// texts are the text attributes state holds.
func (p projectProvider) texts(t *testing.T, state *tfprotov6.DynamicValue) map[string]string {
	t.Helper()
	value, err := state.Unmarshal(p.schema.ValueType())
	if err != nil {
		t.Fatal(err)
	}
	var attrs map[string]tftypes.Value
	if err := value.As(&attrs); err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	for attr, value := range attrs {
		var text string
		if value.Type().Is(tftypes.String) && value.IsKnown() && !value.IsNull() && value.As(&text) == nil {
			texts[attr] = text
		}
	}
	return texts
}

// TestAccProject creates a project with a provider that holds no token, so
// the provider manages the project with the secret its creation returned.
func TestAccProject(t *testing.T) {
	config := func(name, passwordHash string) string {
		return `
provider "zitadel" {}

resource "zitadel_project" "this" {
  name          = "` + name + `"
  seed_defaults = false
` + passwordHash + `
}
`
	}
	argon2id := `
  password_hash = {
    algorithm = "argon2id"
    time      = 3
    memory    = 65536
    threads   = 4
  }
`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("acceptance", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("zitadel_project.this", "id"),
					resource.TestCheckResourceAttrSet("zitadel_project.this", "project_secret"),
					resource.TestCheckResourceAttrSet("zitadel_project.this", "preview_secret"),
					resource.TestCheckNoResourceAttr("zitadel_project.this", "owning_team_id"),
					resource.TestCheckNoResourceAttr("zitadel_project.this", "password_hash"),
				),
			},
			{
				Config: config("acceptance renamed", argon2id),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zitadel_project.this", "name", "acceptance renamed"),
					resource.TestCheckResourceAttr("zitadel_project.this", "password_hash.algorithm", "argon2id"),
					resource.TestCheckResourceAttr("zitadel_project.this", "password_hash.memory", "65536"),
				),
			},
			{
				// Back to the server's default method.
				Config: config("acceptance renamed", ""),
				Check:  resource.TestCheckNoResourceAttr("zitadel_project.this", "password_hash"),
			},
		},
	})
}

// TestAccProjectWithProjectSecret creates a project with a provider that
// authenticates with the secret of another project, which cannot reach the
// new one: the provider manages it with its own secret.
func TestAccProjectWithProjectSecret(t *testing.T) {
	other := newTestAccProject(t, false)
	config := func(name string) string {
		return other.providerConfig() + `
resource "zitadel_project" "this" {
  name          = "` + name + `"
  seed_defaults = false
}
`
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("created with a project secret"),
				Check:  resource.TestCheckResourceAttr("zitadel_project.this", "name", "created with a project secret"),
			},
			{
				Config: config("renamed with its own secret"),
				Check:  resource.TestCheckResourceAttr("zitadel_project.this", "name", "renamed with its own secret"),
			},
		},
	})
}

// TestAccProjectPasswordHashValidation refuses, at plan time, hash
// parameters the API would refuse only after creating the project.
func TestAccProjectPasswordHashValidation(t *testing.T) {
	config := func(passwordHash string) string {
		return `
provider "zitadel" {}

resource "zitadel_project" "this" {
  name          = "never created"
  password_hash = ` + passwordHash + `
}
`
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config(`{ algorithm = "argon2id", time = 3, memory = 65536 }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`argon2id needs threads`),
			},
			{
				Config:      config(`{ algorithm = "argon2id", time = 3, memory = 65536, threads = 4, cost = 10 }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`argon2id does not take cost`),
			},
			{
				Config:      config(`{ algorithm = "sha2", rounds = 5000, hash = "sha1" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`only sha256 and sha512`),
			},
			{
				Config:      `provider "zitadel" {}` + "\n" + `resource "zitadel_project" "this" { name = "trailing " }`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`start or end with whitespace`),
			},
		},
	})
}
