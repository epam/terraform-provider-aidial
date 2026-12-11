resource "aidial_package" "example" {
  bucket      = "platform"
  path        = "team-a"
  description = "Models the team may use"
  deployments = ["gpt-4o", "claude-sonnet"]
}

# A policy refers to a package as "@<path>". Use `reference` so Terraform
# creates the package first and deletes it last.
resource "aidial_policy" "team_a_cap" {
  bucket   = "platform"
  path     = "team-a-cap"
  kind     = "cap"
  quantity = "cost"
  per      = []
  object   = [aidial_package.example.reference]
  cost     = { month = 100 }
  subject  = [{ function = "TRUE", source = "sub" }]
}
