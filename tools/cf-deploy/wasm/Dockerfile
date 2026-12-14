FROM scratch
LABEL org.opencontainers.image.licenses="AGPL-3.0-only"
COPY --chmod=0555 hasher /hasher
USER 65532:65532
ENV GOMEMLIMIT=384MiB
EXPOSE 8080
ENTRYPOINT ["/hasher"]
