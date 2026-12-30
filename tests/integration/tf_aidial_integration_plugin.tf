# A plugin with nested settings. The test Core loads no plugin code and runs with
# config.write.softValidation, so an id no code declares is accepted; the 422 for it
# is covered by the unit tests. The model names the plugin with `url`, so the apply
# order is checked here and the destroy order after it (the plugin goes last).
resource "aidial_plugin" "tf_aidial_integration_plugin" {
  bucket    = "platform"
  path      = "tf-aidial-ci-test-plugin"
  plugin_id = "tf-aidial-ci-plugin-code"

  settings = {
    deployment = "tf-aidial-ci-test-plugin-model"
    retries    = 2
    verbose    = true
    labels     = ["ci", "plugin"]
    nested = {
      timeout_ms = 500
    }
  }
}

resource "aidial_model" "tf_aidial_integration_plugin_model" {
  bucket   = "platform"
  path     = "tf-aidial-ci-test-plugin-model"
  type     = "CHAT"
  endpoint = "https://example.invalid/v1/chat/completions"

  interfaces = {
    openaiChatCompletions = {
      base_url = aidial_plugin.tf_aidial_integration_plugin.url
    }
  }
}

# A plugin without settings: Core returns `{}`, which must not make the apply fail
# with an inconsistent result (the empty plan after apply is checked by TestAccPlugin).
resource "aidial_plugin" "tf_aidial_integration_plugin_no_settings" {
  bucket    = "platform"
  path      = "tf-aidial-ci-test-plugin-no-settings"
  plugin_id = "tf-aidial-ci-plugin-code"
}

data "aidial_plugin" "tf_aidial_integration_plugin" {
  bucket = aidial_plugin.tf_aidial_integration_plugin.bucket
  path   = aidial_plugin.tf_aidial_integration_plugin.path
}
