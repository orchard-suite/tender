//go:build darwin && cgo

package msalruntime

/*
#include <stdlib.h>
#include "shim.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

// The macOS broker answers a CLI on the redirect URI MSAL keeps for a
// program that is not an app bundle.
const defaultRedirect = "msauth.com.msauth.unsignedapp://auth"

//export tenderMsalDone
func tenderMsalDone(result, id C.uintptr_t) { complete(uintptr(id), uintptr(result)) }

type darwinAPI struct{}

func load(path string) (api, error) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	if msg := C.msal_load(p); msg != nil {
		return nil, errors.New(C.GoString(msg))
	}
	return darwinAPI{}, nil
}

func cstr(s string) (*C.char, func()) {
	p := C.CString(s)
	return p, func() { C.free(unsafe.Pointer(p)) }
}

func (darwinAPI) startup() handle { return handle(C.msal_startup()) }

func (darwinAPI) createAuthParameters(client, authority string, out *handle) handle {
	c, fc := cstr(client)
	defer fc()
	a, fa := cstr(authority)
	defer fa()
	var p C.uintptr_t
	e := C.msal_create_auth_parameters(c, a, &p)
	*out = handle(p)
	return handle(e)
}

func (darwinAPI) setRequestedScopes(p handle, scopes string) handle {
	s, f := cstr(scopes)
	defer f()
	return handle(C.msal_set_requested_scopes(C.uintptr_t(p), s))
}

func (darwinAPI) setRedirectURI(p handle, uri string) handle {
	s, f := cstr(uri)
	defer f()
	return handle(C.msal_set_redirect_uri(C.uintptr_t(p), s))
}

func (darwinAPI) signInSilently(p handle, correlation string, id uintptr, async *handle) handle {
	s, f := cstr(correlation)
	defer f()
	var a C.uintptr_t
	e := C.msal_sign_in_silently(C.uintptr_t(p), s, C.uintptr_t(id), &a)
	*async = handle(a)
	return handle(e)
}

// text reads a string the library copies into a buffer of size bytes.
func text(size *int32, get func(buf *C.char, n *C.int32_t) C.uintptr_t) (string, handle) {
	buf := make([]byte, *size)
	n := C.int32_t(*size)
	e := get((*C.char)(unsafe.Pointer(&buf[0])), &n)
	*size = int32(n)
	if e != 0 {
		return "", handle(e)
	}
	return C.GoString((*C.char)(unsafe.Pointer(&buf[0]))), 0
}

func (darwinAPI) accessToken(r handle, size *int32) (string, handle) {
	return text(size, func(b *C.char, n *C.int32_t) C.uintptr_t { return C.msal_get_access_token(C.uintptr_t(r), b, n) })
}

func (darwinAPI) expiresOn(r handle, t *int64) handle {
	var v C.int64_t
	e := C.msal_get_expires_on(C.uintptr_t(r), &v)
	*t = int64(v)
	return handle(e)
}

func (darwinAPI) resultError(r handle, out *handle) handle {
	var v C.uintptr_t
	e := C.msal_get_error(C.uintptr_t(r), &v)
	*out = handle(v)
	return handle(e)
}

func (darwinAPI) status(e handle, s *int32) handle {
	var v C.int32_t
	x := C.msal_get_status(C.uintptr_t(e), &v)
	*s = int32(v)
	return handle(x)
}

func (darwinAPI) errorCode(e handle, c *int64) handle {
	var v C.int64_t
	x := C.msal_get_error_code(C.uintptr_t(e), &v)
	*c = int64(v)
	return handle(x)
}

func (darwinAPI) errorContext(e handle, size *int32) (string, handle) {
	return text(size, func(b *C.char, n *C.int32_t) C.uintptr_t { return C.msal_get_context(C.uintptr_t(e), b, n) })
}

func (darwinAPI) releaseError(e handle)          { C.msal_release_error(C.uintptr_t(e)) }
func (darwinAPI) releaseAuthResult(r handle)     { C.msal_release_auth_result(C.uintptr_t(r)) }
func (darwinAPI) releaseAuthParameters(p handle) { C.msal_release_auth_parameters(C.uintptr_t(p)) }
func (darwinAPI) releaseAsyncHandle(a handle)    { C.msal_release_async_handle(C.uintptr_t(a)) }
