# The API-managed global settings of a bucket.
data "aidial_global_settings" "example" {
  bucket = "platform"
}

output "spending_mode" {
  value = data.aidial_global_settings.example.spending_limits.mode
}
