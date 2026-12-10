# A router stored in DIAL Core resource storage, for example one managed
# elsewhere with the aidial_router resource.
data "aidial_router" "example" {
  bucket = "platform"
  path   = "my-router"
}

output "router_mode" {
  value = data.aidial_router.example.mode
}
