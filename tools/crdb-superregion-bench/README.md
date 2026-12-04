# CockroachDB super region benchmark (spike, throwaway)

Measures write/read latency per home region on a multi-region CockroachDB Cloud
cluster in three setups: zone survival + PLACEMENT RESTRICTED, super regions
(EU/US/APAC) with zone survival, and super regions with region survival.

Latency is the server-side `service_latency` of each statement on a gateway in
the named region (regional SQL host), so the client location does not matter.

    go mod init bench && go get github.com/jackc/pgx/v5@v5.7.1 github.com/google/uuid@v1.6.0 && go build -o bench .
    CRDB_URL='postgresql://user:pass@<cluster>.j77.cockroachlabs.cloud:26257/defaultdb' ./bench probe
    CRDB_URL=... ./bench all   # creates and drops database `sr`; takes about an hour
