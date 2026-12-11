# A policy assignment stored in DIAL Core. The path is <costObject>/<id>.
data "aidial_policy_assignment" "example" {
  bucket = "platform"
  path   = "project-x/shared-budget"
}

output "assigned_policy" {
  value = data.aidial_policy_assignment.example.policy
}
