# The DIAL Core global settings are a singleton: there is one document per
# bucket and its path is always "global". Preview API.
resource "aidial_global_settings" "example" {
  bucket = "platform"

  # Interceptors applied to every request, in order.
  global_interceptors = ["audit-interceptor"]

  # Upstream status codes DIAL Core retries.
  retriable_error_codes = [502, 503, 504]

  rate_limit_schedule = {
    reset_time     = "00:00"
    timezone       = "UTC"
    week_start_day = "Mon"
  }

  spending_limits = {
    mode                  = "shadow"
    default_cost_object   = "default"
    auto_budget_selection = true
    budget_mandatory      = false
  }

  analytics = {
    secured_subject = [
      {
        function = "EQUAL"
        source   = "roles"
        targets  = ["restricted"]
      },
    ]
  }
}
