# The four images of the platform for the tests of CI, all at once and with the names that the
# tests use: docker buildx bake -f infra/images.hcl --load
# The images for the servers are built in ci.yml, with their version inside.

group "default" {
  targets = ["api", "worker", "moderation", "web"]
}

variable "IMAGES" {
  default = "ghcr.io/vasyliskg/lumen-stream"
}

# For example "type=gha,mode=max". Empty: nothing is saved.
variable "CACHE_TO" {
  default = ""
}

# Without the cache of GitHub, as on another computer, there is only a warning.
function "saved" {
  params = [service]
  result = ["type=gha,scope=test-${service}"]
}

function "save" {
  params = [service]
  result = CACHE_TO == "" ? [] : ["${CACHE_TO},scope=test-${service}"]
}

# Names for a cluster, for infra/compose.yaml and for tests/scripts/stack.sh.
function "names" {
  params = [image, service]
  result = ["${IMAGES}-${image}:ci", "lumen-stream-${service}", "lumen-tests-${service}"]
}

target "api" {
  context    = "backend"
  target     = "api"
  tags       = names("backend", "api")
  cache-from = saved("api")
  cache-to   = save("api")
}

target "worker" {
  context    = "backend"
  target     = "worker"
  tags       = names("worker", "worker")
  cache-from = saved("worker")
  cache-to   = save("worker")
}

target "moderation" {
  context    = "moderation"
  tags       = names("moderation", "moderation")
  cache-from = saved("moderation")
  cache-to   = save("moderation")
}

target "web" {
  context    = "frontend"
  tags       = names("frontend", "web")
  cache-from = saved("web")
  cache-to   = save("web")
}
