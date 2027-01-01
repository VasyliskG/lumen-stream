# Helpers of the tests of the monitoring, on top of the ones of the platform.
# shellcheck shell=bash source-path=SCRIPTDIR
source "$(dirname "${BASH_SOURCE[0]}")/../../k8s/test/lib.sh"

panels=http://127.0.0.1:30301
m() { k -n monitoring "$@"; }
monitor() {
  VARIANT=ci KUBECTL=$PWD/.tools/kubectl KUBECONFIG=$PWD/infra/k8s/test/kubeconfig infra/monitoring/lumen-monitor "$@"
}
password=$(monitor password)
# The password goes through the input: arguments are visible in the list of processes.
grafana() { curl -fsS --max-time 30 -K <(printf 'user = "admin:%s"\n' "$password") "$panels$1" "${@:2}"; }

# ask QUERY [SECONDS [TEXT]]: a query as it stands in a file of a panel, for the last time and
# with this text in the field for the search
ask() {
  jq -n --argjson query "$1" --arg seconds "${2:-3600}" --arg text "${3-video rejected by processing}" '
    (now * 1000 | floor) as $to | ($to - ($seconds | tonumber) * 1000) as $from
    | { from: "\($from)", to: "\($to)", queries: [$query | .intervalMs = 15000 | .maxDataPoints = 200
        | .expr |= (gsub("\\$__rate_interval"; "1m") | gsub("\\$__range"; $seconds + "s")
          | gsub("\\$\\{service:raw\\}"; ".*") | gsub("\\$\\{text:doublequote\\}"; $text | tojson))] }' |
    curl -sS --max-time 30 -K <(printf 'user = "admin:%s"\n' "$password") "$panels/api/ds/query" \
      -H 'Content-Type: application/json' -d @-
}
# number QUERY: the value of a query to VictoriaMetrics, nothing when there is none
number() {
  ask "$(jq -n --arg expr "$1" '{ refId: "A", datasource: { uid: "numbers", type: "prometheus" }, expr: $expr, instant: true }')" 300 |
    jq -r '[.results.A.frames[]?.data.values[1][0]? // empty] | first // empty'
}
# lines QUERY: how many lines of the log fit
lines() {
  ask "$(jq -n --arg expr "$1" '{ refId: "A", datasource: { uid: "logs", type: "victoriametrics-logs-datasource" }, expr: $expr, queryType: "instant", maxLines: 500 }')" |
    jq '[.results.A.frames[]?.data.values[0]? | length] | add // 0'
}
