# A plugin stored in DIAL Core, for example one managed elsewhere with the
# aidial_plugin resource.
data "aidial_plugin" "forward" {
  bucket = "platform"
  path   = "my-plugin"
}

output "forward_plugin_id" {
  value = data.aidial_plugin.forward.plugin_id
}
