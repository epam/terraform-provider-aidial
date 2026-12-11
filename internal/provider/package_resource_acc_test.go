package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func accPackageConfig(path, description string, deployments ...string) string {
	list := ""
	for _, d := range deployments {
		list += fmt.Sprintf("%q, ", d)
	}
	return accProviderConfig() + fmt.Sprintf(`
resource "aidial_package" "p" {
  bucket      = "platform"
  path        = %[1]q
  description = %[2]q
  deployments = [%[3]s]
}

# A policy that names the package: Terraform must create it after the package
# and destroy it first, or Core answers 409 on the package delete.
resource "aidial_policy" "p" {
  bucket   = "platform"
  path     = "%[1]s-policy"
  kind     = "cap"
  quantity = "cost"
  per      = []
  object   = [aidial_package.p.reference]
  cost     = { month = 1 }
  subject  = [{ function = "TRUE", source = "sub" }]
}

data "aidial_package" "p" {
  bucket = aidial_package.p.bucket
  path   = aidial_package.p.path
}
`, path, description, list)
}

func TestAccPackage_lifecycle(t *testing.T) {
	path := accPath(t)
	const res, ds = "aidial_package.p", "data.aidial_package.p"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accPackageConfig(path, "first", "zeta", "alpha"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "id", "platform/"+path),
					resource.TestCheckResourceAttr(res, "reference", "@"+path),
					resource.TestCheckResourceAttr(res, "deployments.#", "2"),
					resource.TestCheckResourceAttr(res, "deployments.0", "zeta"),
					resource.TestCheckResourceAttr(res, "deployments.1", "alpha"),
					resource.TestCheckResourceAttr(res, "description", "first"),
					resource.TestCheckResourceAttrPair(ds, "id", res, "id"),
					resource.TestCheckResourceAttrPair(ds, "reference", res, "reference"),
					resource.TestCheckResourceAttrPair(ds, "deployments.0", res, "deployments.0"),
					resource.TestCheckResourceAttr("aidial_policy.p", "object.0", "@"+path),
				),
			},
			{
				Config: accPackageConfig(path, "second", "alpha"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "deployments.#", "1"),
					resource.TestCheckResourceAttr(res, "description", "second"),
				),
			},
			{
				ResourceName:      res,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) { return "platform/" + path, nil },
			},
		},
	})
}
