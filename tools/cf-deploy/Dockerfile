FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libicu72 libssl3 && rm -rf /var/lib/apt/lists/*
COPY --chmod=0555 launcher /usr/local/bin/nextgen-launcher
LABEL org.opencontainers.image.licenses="AGPL-3.0-only"
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/nextgen-launcher"]
