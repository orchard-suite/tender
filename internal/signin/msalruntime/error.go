package msalruntime

import "fmt"

// Status is MSALRuntime's response status.
type Status int32

// The statuses, as MSALRuntime numbers them.
const (
	Unexpected                    Status = 0
	InteractionRequired           Status = 2
	NoNetwork                     Status = 3
	NetworkTemporarilyUnavailable Status = 4
	ServerTemporarilyUnavailable  Status = 5
	ApiContractViolation          Status = 6
	UserCanceled                  Status = 7
	ApplicationCanceled           Status = 8
	IncorrectConfiguration        Status = 9
	InsufficientBuffer            Status = 10
	AuthorityUntrusted            Status = 11
	UserSwitch                    Status = 12
	AccountUnusable               Status = 13
	UserDataRemovalRequired       Status = 14
	KeyNotFound                   Status = 15
	AccountNotFound               Status = 16
	TransientError                Status = 17
	AccountSwitch                 Status = 18
	RequiredBrokerMissing         Status = 19
	DeviceNotRegistered           Status = 20
	FallbackToNativeMsal          Status = 21
)

var statusText = map[Status]string{
	Unexpected:                    "an unexpected error",
	InteractionRequired:           "the person must sign in on this machine first",
	NoNetwork:                     "no network",
	NetworkTemporarilyUnavailable: "the network is down for now",
	ServerTemporarilyUnavailable:  "the identity provider is down for now",
	ApiContractViolation:          "a call the library refused",
	UserCanceled:                  "the person cancelled",
	ApplicationCanceled:           "Tender cancelled",
	IncorrectConfiguration:        "the client or its redirect URI is not set up for this",
	InsufficientBuffer:            "a buffer too small",
	AuthorityUntrusted:            "an authority the library does not trust",
	UserSwitch:                    "another person signed in",
	AccountUnusable:               "the account cannot be used",
	UserDataRemovalRequired:       "the person's data must be removed",
	KeyNotFound:                   "the device key is missing",
	AccountNotFound:               "no account signed in to this machine",
	TransientError:                "a passing error; try again",
	AccountSwitch:                 "another account signed in",
	RequiredBrokerMissing:         "this machine has no sign-in broker; it is not managed",
	DeviceNotRegistered:           "this machine is not registered with the identity provider",
	FallbackToNativeMsal:          "the broker cannot take this request",
}

func (s Status) String() string {
	if t, ok := statusText[s]; ok {
		return t
	}
	return fmt.Sprintf("status %d", int32(s))
}

// Error is an answer from MSALRuntime that is not a token.
type Error struct {
	Op      string
	Status  Status
	Code    int64
	Context string
}

func (e *Error) Error() string {
	s := fmt.Sprintf("the sign-in broker could not %s: %s (status %d, code %d)", e.Op, e.Status, int32(e.Status), e.Code)
	if e.Context != "" {
		s += ": " + e.Context
	}
	return s
}
