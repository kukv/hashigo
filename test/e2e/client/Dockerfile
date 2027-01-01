FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
RUN apk add --no-cache openssh-client socat
COPY bin/hashigo /usr/local/bin/hashigo
COPY hashigo.yaml scenario.sh /e2e/
# シナリオは e2e_test.go が docker compose exec で段階ごとに呼ぶ。コンテナは常駐させておく
CMD ["sleep", "infinity"]
