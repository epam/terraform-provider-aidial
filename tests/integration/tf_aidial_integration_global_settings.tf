# Global settings are a singleton: this replaces whatever the ephemeral Core
# stores. The values are harmless, so they do not affect the other manifests.
resource "aidial_global_settings" "tf_aidial_integration_global_settings" {
  bucket                = "platform"
  retriable_error_codes = [502, 503]

  rate_limit_schedule = {
    reset_time     = "00:00"
    timezone       = "UTC"
    week_start_day = "Mon"
  }

  spending_limits = {
    mode = "off"
  }
}

data "aidial_global_settings" "tf_aidial_integration_global_settings" {
  bucket = aidial_global_settings.tf_aidial_integration_global_settings.bucket
}
