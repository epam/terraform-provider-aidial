package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// DIAL Core 0.51.0 serves routers (preview). A router declares interfaces, not
// an endpoint, and accepts only the platform bucket.
func accRouterConfig(path, mode string) string {
	// Core rejects decision settings unless mode is decision.
	decision := ""
	if mode == "decision" {
		decision = `
  decision = {
    body          = true
    max_decisions = 3
    timeout_ms    = 500
  }
`
	}
	return accProviderConfig() + fmt.Sprintf(`
resource "aidial_router" "r" {
  bucket       = "platform"
  path         = %[1]q
  display_name = "Acc router"
  user_roles   = ["admin"]
  mode         = %[2]q

  interfaces = {
    openaiChatCompletions = {
      base_url = "http://example.invalid/router"
    }
  }

%[3]s
  default_headers = {
    "X-Team" = "acc"
  }
}

data "aidial_router" "r" {
  bucket = aidial_router.r.bucket
  path   = aidial_router.r.path
}
`, path, mode, decision)
}

func TestAccRouter_lifecycle(t *testing.T) {
	path := accPath(t)
	const res, ds = "aidial_router.r", "data.aidial_router.r"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accRouterConfig(path, "decision"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "id", "platform/"+path),
					resource.TestCheckResourceAttr(res, "mode", "decision"),
					resource.TestCheckResourceAttr(res, "decision.body", "true"),
					resource.TestCheckResourceAttr(res, "decision.max_decisions", "3"),
					resource.TestCheckResourceAttr(res, "decision.timeout_ms", "500"),
					resource.TestCheckResourceAttr(res, "forward_auth_token", "false"),
					resource.TestCheckResourceAttr(res, "max_retry_attempts", "1"),
					resource.TestCheckResourceAttrPair(ds, "id", res, "id"),
					resource.TestCheckResourceAttrPair(ds, "mode", res, "mode"),
					resource.TestCheckResourceAttrPair(ds, "decision.max_decisions", res, "decision.max_decisions"),
					resource.TestCheckResourceAttr(ds, "default_headers.X-Team", "acc"),
				),
			},
			{Config: accRouterConfig(path, "decision"), PlanOnly: true},
			{
				Config: accRouterConfig(path, "proxy"),
				Check:  resource.TestCheckResourceAttr(res, "mode", "proxy"),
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

func TestAccRouter_minimal(t *testing.T) {
	path := accPath(t)
	const res = "aidial_router.r"
	config := accProviderConfig() + fmt.Sprintf(`
resource "aidial_router" "r" {
  bucket = "platform"
  path   = %q
}
`, path)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "forward_auth_token", "false"),
					resource.TestCheckResourceAttr(res, "max_retry_attempts", "1"),
					resource.TestCheckNoResourceAttr(res, "mode"),
					resource.TestCheckNoResourceAttr(res, "decision.%"),
				),
			},
			{Config: config, PlanOnly: true}, // a re-plan shows no change
		},
	})
}
