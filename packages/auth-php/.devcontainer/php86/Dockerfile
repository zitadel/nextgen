FROM public.ecr.aws/docker/library/php:8.6-cli
RUN apt-get update && apt-get install -y --no-install-recommends git libonig-dev make unzip && docker-php-ext-install mbstring
COPY --from=public.ecr.aws/docker/library/composer:2 /usr/bin/composer /usr/local/bin/composer
