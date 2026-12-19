package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"go.zitadel.com/zitadel/v5/api"
)

// TestAccProjectConfiguration configures a project the way a user of the
// provider would: it applies the configuration, and manages users and teams
// against the schema the configuration serves.
func TestAccProjectConfiguration(t *testing.T) {
	project := newTestAccProject(t, false)
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}

	config := func(team, givenName string) string {
		schema := "local.schema"
		attributes := `{ email = "ada@example.com" }`
		if givenName != "" {
			schema = `merge(local.schema, { properties = merge(local.schema.properties, { given_name = { type = "string" } }) })`
			attributes = fmt.Sprintf(`{ email = "ada@example.com", given_name = %q }`, givenName)
		}
		return project.providerConfig() + fmt.Sprintf(`
locals {
  schema = jsondecode(file(%[1]q))
}

resource "zitadel_project_origin" "app" {
  pattern = "https://app.example.com"
  kind    = "primary"
}

resource "zitadel_variable" "plain" {
  name  = "GREETING"
  kind  = "primary"
  value = "hello"
}

resource "zitadel_variable" "secret" {
  name             = "IDP_SECRET"
  kind             = "primary"
  value_wo         = "s3cret"
  value_wo_version = "1"
}

resource "zitadel_configuration" "this" {
  schemas          = [jsonencode(%[3]s)]
  flow_definitions = [file(%[2]q)]
  oauth            = jsonencode({ enabled = true })
  message          = "acceptance test"
  depends_on       = [zitadel_project_origin.app]
}

resource "zitadel_user" "ada" {
  schema     = zitadel_configuration.this.revision_ids["schema/human-user"]
  attributes = jsonencode(%[4]s)
}

resource "zitadel_team" "ops" {
  name = %[5]q
}

resource "zitadel_team_membership" "ada_ops" {
  team_id = zitadel_team.ops.id
  user_id = zitadel_user.ada.id
}

# Owned by the team, and a member of it without a zitadel_team_membership.
resource "zitadel_user" "grace" {
  schema                  = zitadel_configuration.this.revision_ids["schema/human-user"]
  attributes              = jsonencode({ email = "grace@example.com" })
  lifecycle_owner_team_id = zitadel_team.ops.id
}

data "zitadel_user" "ada" {
  identifier = "ADA@example.com"
  depends_on = [zitadel_user.ada]
}

data "zitadel_team" "ops" {
  name = zitadel_team.ops.name
}

data "zitadel_project" "this" {
  depends_on = [zitadel_project_origin.app]
}
`, filepath.Join(testdata, "human-user.json"), filepath.Join(testdata, "default-login.json"), schema, attributes, team)
	}

	const schema = "revision_ids.schema/human-user"
	var firstVersion, firstSchema, secondSchema, lastVersion string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("ops", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zitadel_configuration.this", "project_id", project.ID),
					resource.TestCheckResourceAttr("zitadel_configuration.this", "id", project.ID),
					resource.TestMatchResourceAttr("zitadel_configuration.this", "version", versionPattern),
					resource.TestCheckResourceAttr("zitadel_configuration.this", "live", "true"),
					resource.TestCheckResourceAttr("zitadel_configuration.this", "origins.#", "1"),
					resource.TestCheckResourceAttr("zitadel_configuration.this", "origins.0", "https://app.example.com"),
					resource.TestCheckResourceAttr("zitadel_configuration.this", "revision_ids.%", "3"),
					resource.TestCheckResourceAttrSet("zitadel_configuration.this", "revision_ids.oauth/default"),
					resource.TestCheckResourceAttr("zitadel_user.ada", "identifier", "ada@example.com"),
					resource.TestCheckResourceAttr("zitadel_user.ada", "status", "active"),
					resource.TestCheckNoResourceAttr("zitadel_user.ada", "lifecycle_owner_team_id"),
					resource.TestCheckResourceAttrPair("zitadel_user.grace", "lifecycle_owner_team_id", "zitadel_team.ops", "id"),
					resource.TestCheckResourceAttrPair("data.zitadel_user.ada", "id", "zitadel_user.ada", "id"),
					resource.TestCheckResourceAttrPair("data.zitadel_team.ops", "id", "zitadel_team.ops", "id"),
					resource.TestCheckResourceAttr("data.zitadel_project.this", "id", project.ID),
					resource.TestCheckResourceAttr("data.zitadel_project.this", "origins.0.pattern", "https://app.example.com"),
					resource.TestCheckResourceAttrWith("zitadel_configuration.this", "version", record(&firstVersion)),
					resource.TestCheckResourceAttrWith("zitadel_configuration.this", schema, record(&firstSchema)),
				),
			},
			{
				// A changed schema is a new revision and a new version, and
				// the user moves to the new schema revision.
				Config: config("operations", "Ada"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zitadel_configuration.this", "live", "true"),
					resource.TestCheckResourceAttrPair("zitadel_user.ada", "schema", "zitadel_configuration.this", "revision_ids.schema/human-user"),
					resource.TestCheckResourceAttr("zitadel_team.ops", "name", "operations"),
					resource.TestCheckResourceAttrWith("zitadel_configuration.this", "version", func(version string) error {
						if version == firstVersion {
							return fmt.Errorf("a changed schema kept version %s", version)
						}
						return nil
					}),
					resource.TestCheckResourceAttrWith("zitadel_configuration.this", schema, record(&secondSchema)),
				),
			},
			{
				// A rollback outside Terraform, by applying the first
				// documents again, serves the first schema revision again;
				// the next plan applies Terraform's documents over it.
				PreConfig: func() {
					applyOutsideTerraform(t, project, testdata)
					if served := servedRevision(t, project, "schema", "human-user"); served != firstSchema {
						t.Fatalf("applying the first documents again served schema %s, not %s", served, firstSchema)
					}
				},
				Config:             config("operations", "Ada"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: config("operations", "Ada"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zitadel_configuration.this", "live", "true"),
					resource.TestCheckResourceAttrWith("zitadel_configuration.this", schema, is(&secondSchema)),
				),
			},
			{
				// A primary origin added later serves nothing until the
				// configuration is applied again, which the next plan does.
				PreConfig: func() {
					_, err := successResponse[*api.AddOriginResponse](project.client(t).AddProjectOrigin(context.Background(),
						&api.ProjectOrigin{Pattern: "https://eu.example.com", Kind: api.ProjectOriginKindPrimary},
						api.AddProjectOriginParams{ProjectID: api.ProjectID(project.ID)}))
					if err != nil {
						t.Fatalf("cannot add an origin outside Terraform: %v", err)
					}
				},
				Config:             config("operations", "Ada"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: config("operations", "Ada"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zitadel_configuration.this", "live", "true"),
					resource.TestCheckResourceAttr("zitadel_configuration.this", "origins.#", "2"),
					resource.TestCheckResourceAttrWith("zitadel_configuration.this", schema, is(&secondSchema)),
					resource.TestCheckResourceAttrWith("zitadel_configuration.this", "version", record(&lastVersion)),
				),
			},
			{
				// A changed message applies nothing new: the version and the
				// user that references the schema plan no change.
				Config: strings.Replace(config("operations", "Ada"), `message          = "acceptance test"`,
					`message          = "only the message changed"`, 1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("zitadel_configuration.this", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue("zitadel_configuration.this", tfjsonpath.New("version"),
							knownvalue.StringFunc(func(string) error { return nil })),
						plancheck.ExpectResourceAction("zitadel_user.ada", plancheck.ResourceActionNoop),
					},
				},
				Check: resource.TestCheckResourceAttrWith("zitadel_configuration.this", "version", is(&lastVersion)),
			},
			{
				ResourceName:                         "zitadel_project_origin.app",
				ImportState:                          true,
				ImportStateId:                        project.ID + ":https://app.example.com",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "pattern",
			},
			{
				ResourceName:                         "zitadel_variable.plain",
				ImportState:                          true,
				ImportStateId:                        project.ID + ":GREETING:primary",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
			},
			{
				ResourceName:      "zitadel_user.ada",
				ImportState:       true,
				ImportStateIdFunc: importID("zitadel_user.ada", project.ID),
				ImportStateVerify: true,
			},
			{
				ResourceName:      "zitadel_team.ops",
				ImportState:       true,
				ImportStateIdFunc: importID("zitadel_team.ops", project.ID),
				ImportStateVerify: true,
			},
			{
				ResourceName: "zitadel_team_membership.ada_ops",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					m := s.RootModule().Resources["zitadel_team_membership.ada_ops"].Primary.Attributes
					return m["project_id"] + ":" + m["team_id"] + ":" + m["user_id"], nil
				},
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "user_id",
			},
			{
				// The import holds what the project serves, not the documents.
				ResourceName:            "zitadel_configuration.this",
				ImportState:             true,
				ImportStateId:           project.ID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"schemas", "flow_definitions", "oauth", "message"},
			},
		},
	})
}

// importID returns the `<project_id>:<id>` import ID of the resource name.
func importID(name, projectID string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		r, ok := s.RootModule().Resources[name]
		if !ok {
			return "", fmt.Errorf("no resource %s in state", name)
		}
		return projectID + ":" + r.Primary.ID, nil
	}
}

// record keeps the value of an attribute in *value, for a later step.
func record(value *string) resource.CheckResourceAttrWithFunc {
	return func(got string) error {
		*value = got
		return nil
	}
}

// is checks that an attribute holds the value an earlier step recorded.
func is(want *string) resource.CheckResourceAttrWithFunc {
	return func(got string) error {
		if got != *want {
			return fmt.Errorf("got %s, want %s", got, *want)
		}
		return nil
	}
}

// versionPattern matches the version of an applied configuration.
var versionPattern = regexp.MustCompile(`^dep_[0-9A-Za-z]+$`)

// servedRevision is the revision ID the project serves for the resource of
// kind and handle, or "" when it serves none.
func servedRevision(t *testing.T, project testAccProject, kind, handle string) string {
	t.Helper()
	live, err := successResponse[*api.Configuration](project.client(t).GetConfiguration(context.Background(),
		api.GetConfigurationParams{ProjectID: api.ProjectID(project.ID)}))
	if err != nil {
		t.Fatalf("cannot read what the project serves: %v", err)
	}
	for _, resource := range live.Resources {
		if string(resource.Kind) == kind && resource.Handle == handle {
			return resource.RevisionID
		}
	}
	return ""
}

// applyOutsideTerraform applies the first documents of
// TestAccProjectConfiguration the way `zitadel deploy` would.
func applyOutsideTerraform(t *testing.T, project testAccProject, testdata string) {
	t.Helper()
	document := func(name string) json.RawMessage {
		raw, err := os.ReadFile(filepath.Join(testdata, name))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	body, err := json.Marshal(map[string]any{
		"bundle": map[string]any{
			"schemas":          []json.RawMessage{document("human-user.json")},
			"flow_definitions": []json.RawMessage{document("default-login.json")},
			"oauth":            map[string]bool{"enabled": true},
		},
		"message": "rolled back outside Terraform",
	})
	if err != nil {
		t.Fatal(err)
	}
	request := &api.ApplyRequest{}
	if err := request.UnmarshalJSON(body); err != nil {
		t.Fatal(err)
	}
	if _, err := successResponse[*api.ApplyResponse](project.client(t).PublishConfiguration(context.Background(),
		request, api.PublishConfigurationParams{ProjectID: api.ProjectID(project.ID)})); err != nil {
		t.Fatalf("cannot apply outside Terraform: %v", err)
	}
}
