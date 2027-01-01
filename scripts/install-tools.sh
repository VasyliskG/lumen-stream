#!/usr/bin/env bash
# Downloads pinned lint, security and code generation tools into .tools/ (Linux x86_64).
# Every file is checked against a SHA-256 written here, so a replaced release fails.
#
#   scripts/install-tools.sh                 all tools
#   scripts/install-tools.sh gitleaks trivy  only the named ones
set -euo pipefail

dest="$(git rev-parse --show-toplevel)/.tools"

fetch() { # name, url, sha256
  local name=$1 url=$2 sum=$3 tmp
  tmp=$(mktemp -d)
  # Without --retry-all-errors curl gives up when a TLS connection breaks.
  curl -fsSL --retry 5 --retry-all-errors --connect-timeout 20 -o "$tmp/file" "$url"
  echo "$sum  $tmp/file" | sha256sum --check --quiet
  if [[ $url == *.tar.gz ]]; then
    tar -xzf "$tmp/file" -C "$tmp" "$name"
    install -m 0755 "$tmp/$name" "$dest/$name"
  else
    install -m 0755 "$tmp/file" "$dest/$name"
  fi
  rm -rf "$tmp"
  echo "installed .tools/$name"
}

install_tool() {
  local gh=https://github.com
  case $1 in
    actionlint)
      fetch actionlint "$gh/rhysd/actionlint/releases/download/v1.7.12/actionlint_1.7.12_linux_amd64.tar.gz" \
        8aca8db96f1b94770f1b0d72b6dddcb1ebb8123cb3712530b08cc387b349a3d8 ;;
    gitleaks)
      fetch gitleaks "$gh/gitleaks/gitleaks/releases/download/v8.30.1/gitleaks_8.30.1_linux_x64.tar.gz" \
        551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb ;;
    hadolint)
      fetch hadolint "$gh/hadolint/hadolint/releases/download/v2.17.0/hadolint-Linux-x86_64" \
        f6b18723466c74b16396a3d9a7018a7822592978a7246ddb6f4e2de1357706b3 ;;
    k3d)
      fetch k3d "$gh/k3d-io/k3d/releases/download/v5.9.0/k3d-linux-amd64" \
        06d8f25bc3a971c4eb29e0ff08429b180402db0f4dec838c9eac427e296800a0 ;;
    kube-linter)
      fetch kube-linter "$gh/stackrox/kube-linter/releases/download/v0.8.3/kube-linter-linux" \
        618d299a3e2839c8ca9d86fce0db617be0fba41f0fecbbbfb7fbf1c04299fae1 ;;
    kubeconform)
      fetch kubeconform "$gh/yannh/kubeconform/releases/download/v0.8.0/kubeconform-linux-amd64.tar.gz" \
        9bc2bffbf71f261128533edaf912153948b7ff238f9a531ae6d34466ec287883 ;;
    kubectl) # the version of k3s in infra/k8s
      fetch kubectl https://dl.k8s.io/release/v1.37.4/bin/linux/amd64/kubectl \
        dbb78632a3ce9f64c5dbe98bf4200d3063ef67f806745cdf95caf0e1497f4ca8 ;;
    sqlc)
      fetch sqlc "$gh/sqlc-dev/sqlc/releases/download/v1.32.0/sqlc_1.32.0_linux_amd64.tar.gz" \
        5e7d5d0b13627b92b57f742a7ffeec3bcbf55ffbd99d7df3b70db4a38546fd91 ;;
    squawk)
      fetch squawk "$gh/sbdchd/squawk/releases/download/v2.77.0/squawk-linux-x64" \
        375bf3d208936ea3832a940fbf487f9651d66504b110a8b68cb9619af37d8d77 ;;
    trivy)
      fetch trivy "$gh/aquasecurity/trivy/releases/download/v0.77.0/trivy_0.77.0_Linux-64bit.tar.gz" \
        c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6 ;;
    *)
      echo "unknown tool: $1" >&2
      return 1 ;;
  esac
}

mkdir -p "$dest"
if [[ $# -eq 0 ]]; then
  set -- actionlint gitleaks hadolint k3d kube-linter kubeconform kubectl sqlc squawk trivy
fi
for tool in "$@"; do
  install_tool "$tool"
done
