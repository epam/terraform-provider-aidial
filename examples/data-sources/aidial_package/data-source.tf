# A package stored in DIAL Core, for example one managed elsewhere with the
# aidial_package resource.
data "aidial_package" "team_a" {
  bucket = "platform"
  path   = "team-a"
}

output "team_a_deployments" {
  value = data.aidial_package.team_a.deployments
}
