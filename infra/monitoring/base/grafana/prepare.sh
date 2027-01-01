#!/bin/sh
# Before Grafana starts: the plugin for VictoriaLogs and the files with the sources, the
# panels and the alerts.
set -eu

version=0.36.1
sum=df4348621321aa69f146c7d9583b740338eaef24a55f4fac9f9d1de03ee81cc8
name=victoriametrics-logs-datasource
plugins=/var/lib/grafana/plugins
if [ "$(cat "$plugins/version" 2>/dev/null)" != "$version" ]; then
  url=https://github.com/VictoriaMetrics/victorialogs-datasource/releases/download/v$version/$name-v$version.tar.gz
  archive=/var/lib/grafana/plugin.tar.gz
  curl -fsSL --retry 5 --retry-all-errors --max-time 300 -o "$archive" "$url"
  echo "$sum  $archive" | sha256sum -c -
  rm -rf "${plugins:?}/$name"
  mkdir -p "$plugins"
  # The archive has programs for every system, this computer needs one.
  tar xzf "$archive" -C "$plugins" --exclude='*.map' --exclude='*windows*' --exclude='*darwin*' \
    --exclude='*freebsd*' --exclude='*s390x' --exclude='*linux_arm*'
  rm "$archive"
  echo "$version" >"$plugins/version" # not in the folder of the plugin: its signature covers every file
fi

mkdir -p /provisioning/datasources /provisioning/dashboards /provisioning/alerting /provisioning/plugins
cp /etc/prepare/sources.yaml /provisioning/datasources/
cp /etc/prepare/folder.yaml /provisioning/dashboards/
cp /etc/prepare/rules.yaml /provisioning/alerting/
if [ -n "${TELEGRAM_TOKEN:-}" ] && [ -n "${TELEGRAM_CHAT:-}" ]; then
  cp /etc/prepare/telegram.yaml /provisioning/alerting/contact.yaml
else
  cp /etc/prepare/silent.yaml /provisioning/alerting/contact.yaml
fi
