FROM mirror.gcr.io/library/php:8.6-cli
RUN apt-get update && apt-get install -y --no-install-recommends git libonig-dev make unzip && docker-php-ext-install mbstring
COPY --from=mirror.gcr.io/library/composer:2 /usr/bin/composer /usr/local/bin/composer
