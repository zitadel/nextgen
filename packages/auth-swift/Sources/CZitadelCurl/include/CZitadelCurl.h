#ifndef CZITADEL_CURL_H
#define CZITADEL_CURL_H

#include <stddef.h>

/* One request with the system libcurl. Swift cannot call the variadic
 * curl_easy_setopt, and URLSession cannot connect to a chosen address. */

typedef struct zitadel_curl_cancel zitadel_curl_cancel;

zitadel_curl_cancel *zitadel_curl_cancel_new(void);
void zitadel_curl_cancel_set(zitadel_curl_cancel *cancel);
void zitadel_curl_cancel_free(zitadel_curl_cancel *cancel);

typedef struct {
    long status;
    /* The header lines of the answer, each ended by CR LF. */
    char *headers;
    size_t headers_length;
    char *body;
    size_t body_length;
    int too_large;
} zitadel_curl_answer;

/* `connect_to` is an entry of CURLOPT_CONNECT_TO. Returns 0, or the CURLcode.
 * The answer is freed with zitadel_curl_answer_free in every case. */
int zitadel_curl_send(const char *method, const char *url, const char *const *headers,
                      size_t header_count, const void *body, size_t body_length,
                      const char *connect_to, long timeout_ms, size_t max_bytes,
                      zitadel_curl_cancel *cancel, zitadel_curl_answer *answer);

void zitadel_curl_answer_free(zitadel_curl_answer *answer);

const char *zitadel_curl_message(int code);

#endif
