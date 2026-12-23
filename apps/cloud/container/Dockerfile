# The Go server as a Vercel container (vercel.json's `server` service): the
# binary the `server-go` service's build already compiled, migrated and seeded
# with (../deploy.sh copies it here), so both runtimes serve the same file
# from the same database and only the runtime differs.
FROM gcr.io/distroless/static-debian12

# Vercel sends requests to port 80 unless the project sets PORT.
ENV PORT=80 TRIAL_RUNTIME=container

COPY dist/nextgen-launcher /launcher
ENTRYPOINT ["/launcher"]
