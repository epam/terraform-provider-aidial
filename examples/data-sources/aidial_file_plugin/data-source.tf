# A plugin defined in DIAL Core's static (file) configuration.
data "aidial_file_plugin" "forward" {
  name = "my-plugin"
}

output "forward_plugin_url" {
  value = data.aidial_file_plugin.forward.url
}
