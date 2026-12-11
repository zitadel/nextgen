package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccRoleAssignment(t *testing.T) {
	project := newTestAccProject(t, true)
	config := func(role string) string {
		return project.providerConfig() + `
resource "zitadel_team" "customer" {
  name = "customer"
}

resource "zitadel_role_assignment" "customer" {
  role       = "` + role + `"
  team_id    = zitadel_team.customer.id
  expires_at = "2099-01-01T00:00:00Z"
}
`
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("viewer"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("zitadel_role_assignment.customer", "id"),
					resource.TestCheckResourceAttr("zitadel_role_assignment.customer", "role", "viewer"),
					resource.TestCheckResourceAttrPair("zitadel_role_assignment.customer", "team_id", "zitadel_team.customer", "id"),
				),
			},
			{
				// A role assignment cannot change: a new role replaces it.
				Config: config("editor"),
				Check:  resource.TestCheckResourceAttr("zitadel_role_assignment.customer", "role", "editor"),
			},
			{
				ResourceName:      "zitadel_role_assignment.customer",
				ImportState:       true,
				ImportStateIdFunc: importID("zitadel_role_assignment.customer", project.ID),
				ImportStateVerify: true,
			},
		},
	})
}
