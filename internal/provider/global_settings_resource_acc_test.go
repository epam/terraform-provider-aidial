package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The global settings are a singleton, so this test replaces whatever the
// target Core stores and deletes it at the end. Run it against a throwaway Core.
func accGlobalSettingsConfig(mode string) string {
	return accProviderConfig() + `
resource "aidial_global_settings" "s" {
  bucket                = "platform"
  retriable_error_codes = [502, 503]

  rate_limit_schedule = {
    reset_time     = "00:00"
    timezone       = "UTC"
    week_start_day = "Mon"
  }

  spending_limits = {
    mode = "` + mode + `"
  }
}

data "aidial_global_settings" "s" {
  bucket = aidial_global_settings.s.bucket
}
`
}

func TestAccGlobalSettings_lifecycle(t *testing.T) {
	const res, ds = "aidial_global_settings.s", "data.aidial_global_settings.s"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accGlobalSettingsConfig("shadow"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "id", "platform/global"),
					resource.TestCheckResourceAttr(res, "retriable_error_codes.#", "2"),
					resource.TestCheckResourceAttr(res, "rate_limit_schedule.week_start_day", "Mon"),
					resource.TestCheckResourceAttr(res, "spending_limits.mode", "shadow"),
					resource.TestCheckResourceAttrPair(ds, "id", res, "id"),
					resource.TestCheckResourceAttrPair(ds, "spending_limits.mode", res, "spending_limits.mode"),
				),
			},
			{Config: accGlobalSettingsConfig("shadow"), PlanOnly: true},
			{
				Config: accGlobalSettingsConfig("off"),
				Check:  resource.TestCheckResourceAttr(res, "spending_limits.mode", "off"),
			},
			{
				ResourceName:                         res,
				ImportState:                          true,
				ImportStateId:                        "platform",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "bucket",
			},
		},
	})
}

// Core defaults everything that is not sent; the defaults must read back
// without a diff, and rules must round-trip.
func TestAccGlobalSettings_defaultsAndRules(t *testing.T) {
	const res = "aidial_global_settings.s"
	minimal := accProviderConfig() + `
resource "aidial_global_settings" "s" {
  bucket = "platform"
}
`
	withRules := accProviderConfig() + `
resource "aidial_global_settings" "s" {
  bucket                = "platform"
  retriable_error_codes = []

  analytics = {
    secured_subject = [
      { function = "EQUAL", source = "roles", targets = ["restricted"] },
      { function = "TRUE", source = "any" },
    ]
  }
}
`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: minimal,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "global_interceptors.#", "0"),
					resource.TestCheckResourceAttr(res, "spending_limits.mode", "off"),
					resource.TestCheckResourceAttr(res, "rate_limit_schedule.timezone", "UTC"),
					resource.TestCheckResourceAttr(res, "analytics.secured_subject.#", "0"),
				),
			},
			{Config: minimal, PlanOnly: true},
			{
				Config: withRules,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "analytics.secured_subject.#", "2"),
					resource.TestCheckResourceAttr(res, "analytics.secured_subject.0.targets.0", "restricted"),
					resource.TestCheckResourceAttr(res, "retriable_error_codes.#", "0"),
				),
			},
			{Config: withRules, PlanOnly: true},
		},
	})
}
