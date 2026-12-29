FROM alpine:3.25

RUN apk add --no-cache iptables
COPY --chmod=755 build/init/init.sh /bin/init.sh

ENTRYPOINT ["/bin/init.sh"]
