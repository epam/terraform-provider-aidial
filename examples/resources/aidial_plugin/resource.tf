# The DIAL Core plugin API is a preview and may change. DIAL Core ships no plugin
# code of its own: `plugin_id` must be the id of plugin code that your DIAL Core
# loads from a jar at start, and DIAL Core refuses the plugin (422) otherwise.
resource "aidial_plugin" "example" {
  bucket    = "platform"
  path      = "my-plugin"
  plugin_id = "forward"

  # Free-form settings, read only by the plugin code, which also checks them.
  # They are stored as written, so do not put secrets here.
  settings = {
    deployment = "gpt-4o"
  }
}

# A deployment serves an interface through the plugin when its base URL is
# `dial-plugin://<plugin name>`. Use `url` so Terraform creates the plugin first
# and deletes it last. DIAL Core does not stop you deleting a plugin that a model
# still names, but requests to that model then fail.
resource "aidial_model" "via_plugin" {
  bucket = "platform"
  path   = "my-plugin-model"
  type   = "CHAT"

  interfaces = {
    openaiChatCompletions = {
      base_url = aidial_plugin.example.url
    }
  }
}
