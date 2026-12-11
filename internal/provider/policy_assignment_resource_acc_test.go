package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// An assignment applies a root budget to a cost object. Core requires the
// assignment's cost object to be its path folder and a subject, which the
// provider derives and the configuration sets.

func accAssignmentConfig(policyPath, costObject, ticket string) string {
	return accProviderConfig() + fmt.Sprintf(`
resource "aidial_policy" "budget" {
  bucket   = "platform"
  path     = %[1]q
  kind     = "budget"
  quantity = "cost"
  per      = []
  object   = ["*"]
  cost     = { month = 9 }
  priority = 3
}

resource "aidial_policy_assignment" "a" {
  bucket       = "platform"
  path         = "%[2]s/assignment"
  policy       = aidial_policy.budget.path
  display_name = "Acc assignment"
  description  = "created by an acceptance test"
  ticket       = %[3]q
  source       = "manual"
  expires_at   = "2099-01-01T02:00:00+02:00"
  subject = [
    { function = "EQUAL", source = "roles", targets = ["acc-role"] },
  ]
}

data "aidial_policy_assignment" "a" {
  bucket = aidial_policy_assignment.a.bucket
  path   = aidial_policy_assignment.a.path
}
`, policyPath, costObject, ticket)
}

func TestAccPolicyAssignment_lifecycle(t *testing.T) {
	policyPath := accPath(t)
	costObject := accPath(t)
	const res, ds = "aidial_policy_assignment.a", "data.aidial_policy_assignment.a"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accAssignmentConfig(policyPath, costObject, "T-1"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "id", "platform/"+costObject+"/assignment"),
					resource.TestCheckResourceAttr(res, "cost_object", costObject),
					resource.TestCheckResourceAttr(res, "policy", policyPath),
					resource.TestCheckResourceAttr(res, "ticket", "T-1"),
					resource.TestCheckResourceAttr(res, "expires_at", "2099-01-01T02:00:00+02:00"),
					resource.TestCheckResourceAttr(res, "subject.0.targets.0", "acc-role"),
					resource.TestCheckNoResourceAttr(res, "attached_to"),
					resource.TestCheckResourceAttrPair(ds, "id", res, "id"),
					resource.TestCheckResourceAttrPair(ds, "cost_object", res, "cost_object"),
					resource.TestCheckResourceAttrPair(ds, "policy", res, "policy"),
				),
			},
			{Config: accAssignmentConfig(policyPath, costObject, "T-1"), PlanOnly: true},
			{
				Config: accAssignmentConfig(policyPath, costObject, "T-2"),
				Check:  resource.TestCheckResourceAttr(res, "ticket", "T-2"),
			},
			{
				ResourceName:      res,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return "platform/" + costObject + "/assignment", nil
				},
			},
		},
	})
}

func TestAccPolicyAssignment_coreRejectsMissingSubject(t *testing.T) {
	config := accProviderConfig() + fmt.Sprintf(`
resource "aidial_policy" "budget" {
  bucket   = "platform"
  path     = %q
  kind     = "budget"
  quantity = "cost"
  per      = []
  object   = ["*"]
  cost     = { month = 1 }
  priority = 1
}

resource "aidial_policy_assignment" "a" {
  bucket = "platform"
  path   = "%s/assignment"
  policy = aidial_policy.budget.path
}
`, accPath(t), accPath(t))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{Config: config, ExpectError: regexp.MustCompile(`subject is pinned by neither the policy nor the assignment`)},
		},
	})
}

func TestAccPolicyAssignment_pathNeedsCostObject(t *testing.T) {
	config := accProviderConfig() + `
resource "aidial_policy_assignment" "a" {
  bucket = "platform"
  path   = "no-folder"
  policy = "x"
}
`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile(`<costObject>/<id>`)},
		},
	})
}
