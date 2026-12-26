//go:build windows

package cli

// The callback variants of the access-allowed and access-denied entries start like the plain ones: the header, the mask, then the trustee's SID.
const (
	accessAllowedCallbackACEType = 9
	accessDeniedCallbackACEType  = 10
)
