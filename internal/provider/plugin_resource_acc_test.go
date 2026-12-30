package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// DIAL Core 0.51 serves plugins (preview) and checks every plugin entity against
// the plugin code it loads from jars. The throwaway Core of `make testacc` loads
// none and runs with config.write.softValidation, so an id no code declares is
// accepted here. The 422 Core answers for an unknown id or rejected settings is
// covered by the unit tests, not by these.

func accPluginConfig(path, pluginID, settings string) string {
	return accProviderConfig() + fmt.Sprintf(`
resource "aidial_plugin" "p" {
  bucket    = "platform"
  path      = %[1]q
  plugin_id = %[2]q
%[3]s
}

data "aidial_plugin" "p" {
  bucket = aidial_plugin.p.bucket
  path   = aidial_plugin.p.path
}
`, path, pluginID, settings)
}

func TestAccPlugin_lifecycle(t *testing.T) {
	path := accPath(t)
	const res, ds = "aidial_plugin.p", "data.aidial_plugin.p"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accPluginConfig(path, "tf-acc-plugin-code", `
  settings = {
    deployment = "gpt"
    retries    = 2
    verbose    = true
    labels     = ["a", "b"]
    nested     = { timeout_ms = 500 }
  }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "id", "platform/"+path),
					resource.TestCheckResourceAttr(res, "plugin_id", "tf-acc-plugin-code"),
					resource.TestCheckResourceAttr(res, "url", "dial-plugin://"+path),
					resource.TestCheckResourceAttr(res, "settings.deployment", "gpt"),
					resource.TestCheckResourceAttr(res, "settings.retries", "2"),
					resource.TestCheckResourceAttr(res, "settings.nested.timeout_ms", "500"),
					resource.TestCheckResourceAttrPair(ds, "id", res, "id"),
					resource.TestCheckResourceAttrPair(ds, "plugin_id", res, "plugin_id"),
					resource.TestCheckResourceAttrPair(ds, "url", res, "url"),
					resource.TestCheckResourceAttrPair(ds, "settings.deployment", res, "settings.deployment"),
				),
			},
			{
				Config: accPluginConfig(path, "tf-acc-plugin-code-2", `
  settings = {
    deployment = "claude"
  }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "plugin_id", "tf-acc-plugin-code-2"),
					resource.TestCheckResourceAttr(res, "settings.deployment", "claude"),
					resource.TestCheckNoResourceAttr(res, "settings.retries"),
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

// Core returns `settings: {}` for a plugin stored without settings; that must
// neither fail the apply nor show as a change, and settings can be added and removed.
func TestAccPlugin_settingsAddedAndRemoved(t *testing.T) {
	path := accPath(t)
	const res = "aidial_plugin.p"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accPluginConfig(path, "tf-acc-plugin-code", ""),
				Check:  resource.TestCheckNoResourceAttr(res, "settings"),
			},
			{
				Config: accPluginConfig(path, "tf-acc-plugin-code", `settings = { greeting = "hello" }`),
				Check:  resource.TestCheckResourceAttr(res, "settings.greeting", "hello"),
			},
			{
				Config: accPluginConfig(path, "tf-acc-plugin-code", `settings = {}`),
				Check:  resource.TestCheckResourceAttr(res, "settings.%", "0"),
			},
			{
				Config: accPluginConfig(path, "tf-acc-plugin-code", ""),
				Check:  resource.TestCheckNoResourceAttr(res, "settings"),
			},
		},
	})
}

func TestAccPlugin_deletedOutsideTerraform(t *testing.T) {
	path := accPath(t)
	// The resource alone: a data source for the plugin would (rightly) fail the plan
	// once the plugin is gone, before the resource could show the drift.
	config := accProviderConfig() + fmt.Sprintf(`
resource "aidial_plugin" "p" {
  bucket    = "platform"
  path      = %q
  plugin_id = "tf-acc-plugin-code"
  settings  = { greeting = "hello" }
}
`, path)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: accProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig:          func() { accDelete(t, "/v1/plugins/platform/"+path) },
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{Config: config}, // the apply recreates it
		},
	})
}
