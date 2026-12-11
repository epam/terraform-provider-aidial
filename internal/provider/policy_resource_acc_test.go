package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// DIAL Core 0.51.0 serves policies and policy assignments (preview). A cap
// pins its own subject or applies to everybody and takes no priority; a budget
// needs a priority. The cost-object folder of a path is the budget's cost object.

func accPolicyConfig(capPath, budgetPath string, capDay, budgetMonth int) string {
	return accProviderConfig() + fmt.Sprintf(`
resource "aidial_policy" "cap" {
  bucket   = "platform"
  path     = %[1]q
  kind     = "cap"
  quantity = "cost"
  per      = []
  object   = ["*"]
  cost     = { day = %[3]d }
}

resource "aidial_policy" "budget" {
  bucket       = "platform"
  path         = %[2]q
  kind         = "budget"
  quantity     = "cost"
  per          = ["subject", "object"]
  object       = ["acc-model-b", "acc-model-a"]
  cost         = { day = 1, month = %[4]d }
  priority     = 7
  display_name = "Acc budget"
  subject = [
    { function = "EQUAL", source = "roles", targets = ["b-role", "a-role"] },
    { function = "REGEX", source = "sub", targets = ["acc-.*"] },
  ]
}

data "aidial_policy" "budget" {
  bucket = aidial_policy.budget.bucket
  path   = aidial_policy.budget.path
}
`, capPath, budgetPath, capDay, budgetMonth)
}

func TestAccPolicy_lifecycle(t *testing.T) {
	capPath := accPath(t)
	budgetPath := accPath(t) + "/budget" // a project policy: the folder is its cost object
	const capRes, budgetRes, ds = "aidial_policy.cap", "aidial_policy.budget", "data.aidial_policy.budget"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accPolicyConfig(capPath, budgetPath, 10, 5),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(capRes, "id", "platform/"+capPath),
					resource.TestCheckResourceAttr(capRes, "per.#", "0"),
					resource.TestCheckResourceAttr(capRes, "object.#", "1"),
					resource.TestCheckTypeSetElemAttr(capRes, "object.*", "*"),
					resource.TestCheckResourceAttr(capRes, "cost.day", "10"),
					resource.TestCheckNoResourceAttr(capRes, "cost.month"),
					resource.TestCheckNoResourceAttr(capRes, "priority"),
					resource.TestCheckNoResourceAttr(capRes, "subject.#"),

					resource.TestCheckResourceAttr(budgetRes, "id", "platform/"+budgetPath),
					resource.TestCheckResourceAttr(budgetRes, "per.0", "subject"),
					resource.TestCheckResourceAttr(budgetRes, "per.1", "object"),
					resource.TestCheckResourceAttr(budgetRes, "object.#", "2"),
					resource.TestCheckTypeSetElemAttr(budgetRes, "object.*", "acc-model-b"),
					resource.TestCheckResourceAttr(budgetRes, "cost.month", "5"),
					resource.TestCheckResourceAttr(budgetRes, "priority", "7"),
					resource.TestCheckResourceAttr(budgetRes, "subject.#", "2"),
					resource.TestCheckResourceAttr(budgetRes, "subject.0.targets.0", "b-role"),
					resource.TestCheckResourceAttrPair(ds, "id", budgetRes, "id"),
					resource.TestCheckResourceAttrPair(ds, "cost.month", budgetRes, "cost.month"),
					resource.TestCheckResourceAttrPair(ds, "subject.1.function", budgetRes, "subject.1.function"),
				),
			},
			{Config: accPolicyConfig(capPath, budgetPath, 10, 5), PlanOnly: true},
			{
				Config: accPolicyConfig(capPath, budgetPath, 20, 6),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(capRes, "cost.day", "20"),
					resource.TestCheckResourceAttr(budgetRes, "cost.month", "6"),
				),
			},
			{
				ResourceName:      budgetRes,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) { return "platform/" + budgetPath, nil },
			},
			{
				ResourceName:      capRes,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) { return "platform/" + capPath, nil },
			},
		},
	})
}

func TestAccPolicy_removedOutsideTerraformIsRecreated(t *testing.T) {
	capPath := accPath(t)
	config := accProviderConfig() + fmt.Sprintf(`
resource "aidial_policy" "cap" {
  bucket   = "platform"
  path     = %q
  kind     = "cap"
  quantity = "cost"
  per      = []
  object   = ["*"]
  cost     = { month = 3 }
}
`, capPath)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig:          func() { accDelete(t, "/v1/policies/platform/"+capPath) },
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{Config: config}, // the apply recreates it
		},
	})
}

func TestAccPolicy_rejectedByCoreShowsItsMessage(t *testing.T) {
	// Core answers 422 for a cap with quantity "requests"; the provider does not check that.
	config := accProviderConfig() + fmt.Sprintf(`
resource "aidial_policy" "cap" {
  bucket   = "platform"
  path     = %q
  kind     = "cap"
  quantity = "requests"
  per      = []
  object   = ["*"]
  cost     = { day = 1 }
}
`, accPath(t))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{Config: config, ExpectError: regexp.MustCompile(`a cap must have quantity 'cost'`)},
		},
	})
}
