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
// none.
func TestProjectIsCreatedInItsResidency(t *testing.T) {
	for _, tt := range []struct{ name, residency, id, target string }{
		{name: "in a cell", residency: "us1", id: "proj_us1_01M9A4M28BGASK74HRPCH1KEW2", target: "/api/v1/projects?residency=us1"},
		{name: "without cells", id: "proj_local_01M9A4M28BGASK74HRPCH1KEW2", target: "/api/v1/projects"},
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
				case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/projects/"+tt.id):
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

			created := applyProject(t, server.URL, "header.payload.signature", config)

			if created["id"] != tt.id || created["residency"] != tt.residency {
				t.Errorf("the state holds %v, want %s in %q", created, tt.id, tt.residency)
			}
			if !slices.Equal(creates, []string{tt.target}) {
				t.Errorf("created at %q, want once at %q", creates, tt.target)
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

// applyProject creates a zitadel_project of attributes as Terraform's apply does,
// through the provider's own server configured with url and token, and returns
// the text attributes of the state it leaves.
func applyProject(t *testing.T, url, token string, attributes map[string]any) map[string]string {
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
	failOn := func(diagnostics []*tfprotov6.Diagnostic) {
		t.Helper()
		for _, d := range diagnostics {
			if d.Severity == tfprotov6.DiagnosticSeverityError {
				t.Fatalf("%s: %s", d.Summary, d.Detail)
			}
		}
	}

	configured, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{
		Config: objectOf(t, schemas.Provider, map[string]any{"url": url, "token": token}),
	})
	if err != nil {
		t.Fatal(err)
	}
	failOn(configured.Diagnostics)

	schema := schemas.ResourceSchemas["zitadel_project"]
	typ := schema.ValueType()
	none, err := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, nil))
	if err != nil {
		t.Fatal(err)
	}
	config := objectOf(t, schema, attributes)
	planned, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName: "zitadel_project", PriorState: &none, ProposedNewState: config, Config: config,
	})
	if err != nil {
		t.Fatal(err)
	}
	failOn(planned.Diagnostics)
	applied, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName: "zitadel_project", PriorState: &none, PlannedState: planned.PlannedState, Config: config,
	})
	if err != nil {
		t.Fatal(err)
	}
	failOn(applied.Diagnostics)

	state, err := applied.NewState.Unmarshal(typ)
	if err != nil {
		t.Fatal(err)
	}
	var attrs map[string]tftypes.Value
	if err := state.As(&attrs); err != nil {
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
