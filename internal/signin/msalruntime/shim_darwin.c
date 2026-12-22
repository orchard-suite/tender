//go:build darwin && cgo

#include <dlfcn.h>
#include "shim.h"

typedef uintptr_t H;
typedef void (*completion)(H result, void *data);

static H (*p_Startup)(void);
static H (*p_CreateAuthParameters)(const char *, const char *, H *);
static H (*p_SetRequestedScopes)(H, const char *);
static H (*p_SetRedirectUri)(H, const char *);
static H (*p_SignInSilentlyAsync)(H, const char *, completion, void *, H *);
static H (*p_GetAccessToken)(H, char *, int32_t *);
static H (*p_GetExpiresOn)(H, int64_t *);
static H (*p_GetError)(H, H *);
static H (*p_GetStatus)(H, int32_t *);
static H (*p_GetErrorCode)(H, int64_t *);
static H (*p_GetContext)(H, char *, int32_t *);
static int (*p_ReleaseError)(H);
static H (*p_ReleaseAuthResult)(H);
static H (*p_ReleaseAuthParameters)(H);
static H (*p_ReleaseAsyncHandle)(H);

extern void tenderMsalDone(uintptr_t result, uintptr_t id);

static void done(H result, void *data) { tenderMsalDone(result, (uintptr_t)data); }

#define SYM(n)                                                  \
	if (!(*(void **)(&p_##n) = dlsym(lib, "MSALRUNTIME_" #n))) \
		return "the library has no MSALRUNTIME_" #n;

const char *msal_load(const char *path) {
	void *lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
	if (!lib)
		return dlerror();
	SYM(Startup)
	SYM(CreateAuthParameters)
	SYM(SetRequestedScopes)
	SYM(SetRedirectUri)
	SYM(SignInSilentlyAsync)
	SYM(GetAccessToken)
	SYM(GetExpiresOn)
	SYM(GetError)
	SYM(GetStatus)
	SYM(GetErrorCode)
	SYM(GetContext)
	SYM(ReleaseError)
	SYM(ReleaseAuthResult)
	SYM(ReleaseAuthParameters)
	SYM(ReleaseAsyncHandle)
	return 0;
}

H msal_startup(void) { return p_Startup(); }
H msal_create_auth_parameters(const char *c, const char *a, H *out) { return p_CreateAuthParameters(c, a, out); }
H msal_set_requested_scopes(H p, const char *s) { return p_SetRequestedScopes(p, s); }
H msal_set_redirect_uri(H p, const char *u) { return p_SetRedirectUri(p, u); }
H msal_sign_in_silently(H p, const char *corr, uintptr_t id, H *async) {
	return p_SignInSilentlyAsync(p, corr, done, (void *)id, async);
}
H msal_get_access_token(H r, char *b, int32_t *n) { return p_GetAccessToken(r, b, n); }
H msal_get_expires_on(H r, int64_t *t) { return p_GetExpiresOn(r, t); }
H msal_get_error(H r, H *e) { return p_GetError(r, e); }
H msal_get_status(H e, int32_t *s) { return p_GetStatus(e, s); }
H msal_get_error_code(H e, int64_t *c) { return p_GetErrorCode(e, c); }
H msal_get_context(H e, char *b, int32_t *n) { return p_GetContext(e, b, n); }
void msal_release_error(H e) { p_ReleaseError(e); }
void msal_release_auth_result(H r) { p_ReleaseAuthResult(r); }
void msal_release_auth_parameters(H p) { p_ReleaseAuthParameters(p); }
void msal_release_async_handle(H a) { p_ReleaseAsyncHandle(a); }
