// MSALRuntime's functions as Tender calls them, loaded with dlopen. Every
// handle is a uintptr_t, so Go never holds a C pointer.
#include <stdint.h>

const char *msal_load(const char *path);
uintptr_t msal_startup(void);
uintptr_t msal_create_auth_parameters(const char *client, const char *authority, uintptr_t *out);
uintptr_t msal_set_requested_scopes(uintptr_t p, const char *scopes);
uintptr_t msal_set_redirect_uri(uintptr_t p, const char *uri);
uintptr_t msal_sign_in_silently(uintptr_t p, const char *correlation, uintptr_t id, uintptr_t *async);
uintptr_t msal_get_access_token(uintptr_t r, char *buf, int32_t *size);
uintptr_t msal_get_expires_on(uintptr_t r, int64_t *t);
uintptr_t msal_get_error(uintptr_t r, uintptr_t *e);
uintptr_t msal_get_status(uintptr_t e, int32_t *s);
uintptr_t msal_get_error_code(uintptr_t e, int64_t *c);
uintptr_t msal_get_context(uintptr_t e, char *buf, int32_t *size);
void msal_release_error(uintptr_t e);
void msal_release_auth_result(uintptr_t r);
void msal_release_auth_parameters(uintptr_t p);
void msal_release_async_handle(uintptr_t a);
