FROM public.ecr.aws/docker/library/php:8.6-cli
RUN apt-get update && apt-get install -y --no-install-recommends git make unzip
COPY --from=public.ecr.aws/docker/library/composer:2 /usr/bin/composer /usr/local/bin/composer
