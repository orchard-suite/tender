//go:build windows

package msalruntime

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Web Account Manager does not use the redirect URI, but MSALRuntime
// wants one that parses.
const defaultRedirect = "https://login.microsoftonline.com/common/oauth2/nativeclient"

type windowsAPI struct {
	startup_, createAuthParameters_, setRequestedScopes_, setRedirectURI_, signInSilently_,
	accessToken_, expiresOn_, resultError_, status_, errorCode_, errorContext_,
	releaseError_, releaseAuthResult_, releaseAuthParameters_, releaseAsyncHandle_ *windows.Proc
}

var (
	doneOnce sync.Once
	doneCB   uintptr
)

func load(path string) (api, error) {
	dll, err := windows.LoadDLL(path)
	if err != nil {
		return nil, err
	}
	a := &windowsAPI{}
	for name, p := range map[string]**windows.Proc{
		"Startup":               &a.startup_,
		"CreateAuthParameters":  &a.createAuthParameters_,
		"SetRequestedScopes":    &a.setRequestedScopes_,
		"SetRedirectUri":        &a.setRedirectURI_,
		"SignInSilentlyAsync":   &a.signInSilently_,
		"GetAccessToken":        &a.accessToken_,
		"GetExpiresOn":          &a.expiresOn_,
		"GetError":              &a.resultError_,
		"GetStatus":             &a.status_,
		"GetErrorCode":          &a.errorCode_,
		"GetContext":            &a.errorContext_,
		"ReleaseError":          &a.releaseError_,
		"ReleaseAuthResult":     &a.releaseAuthResult_,
		"ReleaseAuthParameters": &a.releaseAuthParameters_,
		"ReleaseAsyncHandle":    &a.releaseAsyncHandle_,
	} {
		proc, err := dll.FindProc("MSALRUNTIME_" + name)
		if err != nil {
			return nil, fmt.Errorf("the library has no MSALRUNTIME_%s", name)
		}
		*p = proc
	}
	doneOnce.Do(func() {
		doneCB = windows.NewCallback(func(result, id uintptr) uintptr {
			complete(id, result)
			return 0
		})
	})
	return a, nil
}

func wstr(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p, _ = windows.UTF16PtrFromString("")
	}
	return p
}

func (a *windowsAPI) startup() handle {
	r, _, _ := a.startup_.Call()
	return r
}

func (a *windowsAPI) createAuthParameters(client, authority string, out *handle) handle {
	r, _, _ := a.createAuthParameters_.Call(uintptr(unsafe.Pointer(wstr(client))), uintptr(unsafe.Pointer(wstr(authority))), uintptr(unsafe.Pointer(out)))
	return r
}

func (a *windowsAPI) setRequestedScopes(p handle, scopes string) handle {
	r, _, _ := a.setRequestedScopes_.Call(p, uintptr(unsafe.Pointer(wstr(scopes))))
	return r
}

func (a *windowsAPI) setRedirectURI(p handle, uri string) handle {
	r, _, _ := a.setRedirectURI_.Call(p, uintptr(unsafe.Pointer(wstr(uri))))
	return r
}

func (a *windowsAPI) signInSilently(p handle, correlation string, id uintptr, async *handle) handle {
	r, _, _ := a.signInSilently_.Call(p, uintptr(unsafe.Pointer(wstr(correlation))), doneCB, id, uintptr(unsafe.Pointer(async)))
	return r
}

// text reads a string the library copies into a buffer of size characters.
func text(proc *windows.Proc, h handle, size *int32) (string, handle) {
	buf := make([]uint16, *size)
	r, _, _ := proc.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(size)))
	if r != 0 {
		return "", r
	}
	return windows.UTF16ToString(buf), 0
}

func (a *windowsAPI) accessToken(r handle, size *int32) (string, handle) {
	return text(a.accessToken_, r, size)
}

func (a *windowsAPI) expiresOn(r handle, t *int64) handle {
	x, _, _ := a.expiresOn_.Call(r, uintptr(unsafe.Pointer(t)))
	return x
}

func (a *windowsAPI) resultError(r handle, out *handle) handle {
	x, _, _ := a.resultError_.Call(r, uintptr(unsafe.Pointer(out)))
	return x
}

func (a *windowsAPI) status(e handle, s *int32) handle {
	x, _, _ := a.status_.Call(e, uintptr(unsafe.Pointer(s)))
	return x
}

func (a *windowsAPI) errorCode(e handle, c *int64) handle {
	x, _, _ := a.errorCode_.Call(e, uintptr(unsafe.Pointer(c)))
	return x
}

func (a *windowsAPI) errorContext(e handle, size *int32) (string, handle) {
	return text(a.errorContext_, e, size)
}

func (a *windowsAPI) releaseError(e handle)          { a.releaseError_.Call(e) }
func (a *windowsAPI) releaseAuthResult(r handle)     { a.releaseAuthResult_.Call(r) }
func (a *windowsAPI) releaseAuthParameters(p handle) { a.releaseAuthParameters_.Call(p) }
func (a *windowsAPI) releaseAsyncHandle(h handle)    { a.releaseAsyncHandle_.Call(h) }
