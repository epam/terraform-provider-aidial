package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccFileGlobalSettings_dataSource(t *testing.T) {
	const ds = "data.aidial_file_global_settings.s"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{{
			Config: accProviderConfig() + `data "aidial_file_global_settings" "s" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(ds, "id", "global"),
				resource.TestCheckResourceAttrSet(ds, "spending_limits.mode"),
				resource.TestCheckResourceAttrSet(ds, "rate_limit_schedule.timezone"),
			),
		}},
	})
}
