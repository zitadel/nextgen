# The cloud's server image (deploy/cloud/image) plus the certificates that
# RDS and Aurora sign their server certificate with, which no system store
# holds: CLOUD_DATABASE_URL names the file as sslrootcert.
ARG SERVER_IMAGE
FROM ${SERVER_IMAGE}
ADD --chmod=644 https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem /etc/nextgen/rds.pem
