# A policy stored in DIAL Core, for example one managed elsewhere with the
# aidial_policy resource.
data "aidial_policy" "example" {
  bucket = "platform"
  path   = "team-a/monthly-budget"
}

output "policy_priority" {
  value = data.aidial_policy.example.priority
}
