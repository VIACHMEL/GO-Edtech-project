#!/usr/bin/env bash
# Run from outside the container, for example on the SSH relay.
set -euo pipefail
host=lentium.promodetector.top
mode=${1:-maintenance}
case "$mode" in
    maintenance) login=503 ;;
    live) login=200 ;;
    *) echo "Use maintenance or live" >&2; exit 2 ;;
esac
request=(curl --noproxy '*' -sS --max-time 12)
redirect=$("${request[@]}" -o /dev/null -w '%{http_code} %{redirect_url}' "http://$host/login/")
[[ $redirect == "301 https://$host/login/" || $redirect == "308 https://$host/login/" ]]
echo "HTTP redirect: $redirect"
[[ $("${request[@]}" -f "https://$host/health") == '{"status":"ok"}' ]]
echo 'HTTPS health OK'
status=$("${request[@]}" -o /dev/null -w '%{http_code}' "https://$host/login/")
echo "HTTPS login: $status"
[[ $status == "$login" ]]
for path in /health /login/; do
    status=$("${request[@]}" -H "Host: $host" -H 'X-Forwarded-Proto: https' \
        -H 'X-Forwarded-For: 172.25.0.1' -o /dev/null -w '%{http_code}' "http://13.143.181.23:8008$path")
    echo "Direct HTTP $path: $status"
    [[ $status == 403 ]]
done
