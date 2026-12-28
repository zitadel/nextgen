#include "CZitadelCurl.h"

#include <curl/curl.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>

struct zitadel_curl_cancel {
    atomic_int set;
};

zitadel_curl_cancel *zitadel_curl_cancel_new(void) {
    zitadel_curl_cancel *cancel = malloc(sizeof *cancel);
    if (cancel != NULL) atomic_init(&cancel->set, 0);
    return cancel;
}

void zitadel_curl_cancel_set(zitadel_curl_cancel *cancel) { atomic_store(&cancel->set, 1); }

void zitadel_curl_cancel_free(zitadel_curl_cancel *cancel) { free(cancel); }

typedef struct {
    zitadel_curl_answer *answer;
    size_t max_bytes;
} sink;

static int append(char **to, size_t *length, const char *data, size_t added) {
    char *grown = realloc(*to, *length + added + 1);
    if (grown == NULL) return 0;
    memcpy(grown + *length, data, added);
    *length += added;
    grown[*length] = 0;
    *to = grown;
    return 1;
}

static size_t on_body(char *data, size_t size, size_t count, void *context) {
    sink *out = context;
    size_t added = size * count;
    if (added > out->max_bytes - out->answer->body_length) {
        out->answer->too_large = 1;
        return 0;
    }
    return append(&out->answer->body, &out->answer->body_length, data, added) ? added : 0;
}

static size_t on_header(char *data, size_t size, size_t count, void *context) {
    sink *out = context;
    size_t added = size * count;
    /* A new status line starts a new answer, as after 100 Continue. */
    if (added >= 5 && memcmp(data, "HTTP/", 5) == 0) {
        out->answer->headers_length = 0;
        return added;
    }
    if (added > out->max_bytes - out->answer->headers_length) {
        out->answer->too_large = 1;
        return 0;
    }
    return append(&out->answer->headers, &out->answer->headers_length, data, added) ? added : 0;
}

static int on_progress(void *context, curl_off_t a, curl_off_t b, curl_off_t c, curl_off_t d) {
    (void)a;
    (void)b;
    (void)c;
    (void)d;
    return atomic_load(&((zitadel_curl_cancel *)context)->set);
}

static pthread_once_t started = PTHREAD_ONCE_INIT;

static void start(void) { curl_global_init(CURL_GLOBAL_DEFAULT); }

int zitadel_curl_send(const char *method, const char *url, const char *const *headers,
                      size_t header_count, const void *body, size_t body_length,
                      const char *connect_to, long timeout_ms, size_t max_bytes,
                      zitadel_curl_cancel *cancel, zitadel_curl_answer *answer) {
    memset(answer, 0, sizeof *answer);
    pthread_once(&started, start);
    CURL *curl = curl_easy_init();
    if (curl == NULL) return CURLE_FAILED_INIT;

    struct curl_slist *lines = curl_slist_append(NULL, "Expect:");
    for (size_t index = 0; index < header_count; index++) {
        lines = curl_slist_append(lines, headers[index]);
    }
    struct curl_slist *targets = curl_slist_append(NULL, connect_to);
    sink out = {answer, max_bytes};

    curl_easy_setopt(curl, CURLOPT_URL, url);
    curl_easy_setopt(curl, CURLOPT_PROTOCOLS_STR, "http,https");
    curl_easy_setopt(curl, CURLOPT_CONNECT_TO, targets);
    /* A proxy of the environment would look the name up again. */
    curl_easy_setopt(curl, CURLOPT_PROXY, "");
    curl_easy_setopt(curl, CURLOPT_FOLLOWLOCATION, 0L);
    curl_easy_setopt(curl, CURLOPT_NOSIGNAL, 1L);
    curl_easy_setopt(curl, CURLOPT_TIMEOUT_MS, timeout_ms);
    if (strcmp(method, "HEAD") == 0) {
        curl_easy_setopt(curl, CURLOPT_NOBODY, 1L);
    } else {
        if (body_length > 0) {
            curl_easy_setopt(curl, CURLOPT_POSTFIELDSIZE_LARGE, (curl_off_t)body_length);
            curl_easy_setopt(curl, CURLOPT_POSTFIELDS, body);
        }
        curl_easy_setopt(curl, CURLOPT_CUSTOMREQUEST, method);
    }
    curl_easy_setopt(curl, CURLOPT_HTTPHEADER, lines);
    curl_easy_setopt(curl, CURLOPT_WRITEFUNCTION, on_body);
    curl_easy_setopt(curl, CURLOPT_WRITEDATA, &out);
    curl_easy_setopt(curl, CURLOPT_HEADERFUNCTION, on_header);
    curl_easy_setopt(curl, CURLOPT_HEADERDATA, &out);
    curl_easy_setopt(curl, CURLOPT_NOPROGRESS, 0L);
    curl_easy_setopt(curl, CURLOPT_XFERINFOFUNCTION, on_progress);
    curl_easy_setopt(curl, CURLOPT_XFERINFODATA, cancel);

    CURLcode code = curl_easy_perform(curl);
    if (code == CURLE_OK) curl_easy_getinfo(curl, CURLINFO_RESPONSE_CODE, &answer->status);

    curl_slist_free_all(lines);
    curl_slist_free_all(targets);
    curl_easy_cleanup(curl);
    return (int)code;
}

void zitadel_curl_answer_free(zitadel_curl_answer *answer) {
    free(answer->headers);
    free(answer->body);
    answer->headers = NULL;
    answer->body = NULL;
}

const char *zitadel_curl_message(int code) { return curl_easy_strerror((CURLcode)code); }
