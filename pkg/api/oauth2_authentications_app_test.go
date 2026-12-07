package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsValidOAuth2AppChallenge(t *testing.T) {
	assert.True(t, isValidOAuth2AppChallenge("uoLq1LGAK_i1c8DoKW8FDu3lbkMKYH5qi6iqJ0ExjbQ"))
	assert.False(t, isValidOAuth2AppChallenge(""))
	assert.False(t, isValidOAuth2AppChallenge("short"))
	assert.False(t, isValidOAuth2AppChallenge("uoLq1LGAK_i1c8DoKW8FDu3lbkMKYH5qi6iqJ0Exjb="))
	assert.False(t, isValidOAuth2AppChallenge("uoLq1LGAK_i1c8DoKW8FDu3lbkMKYH5qi6iqJ0Exjb|"))
}

func TestIsOAuth2AppVerifierMatched(t *testing.T) {
	// challenge = base64url(sha256(verifier)), as PKCE's S256
	challenge := "uoLq1LGAK_i1c8DoKW8FDu3lbkMKYH5qi6iqJ0ExjbQ"
	assert.True(t, isOAuth2AppVerifierMatched(challenge, "dBjftJeZ4CVP-mJ92K9qkk1Hfy8Se3IL4n5ZEnb-wBc"))
	assert.False(t, isOAuth2AppVerifierMatched(challenge, "dBjftJeZ4CVP-mJ92K9qkk1Hfy8Se3IL4n5ZEnb-wBd"))
	assert.False(t, isOAuth2AppVerifierMatched(challenge, ""))
	assert.False(t, isOAuth2AppVerifierMatched("", ""))
}

func TestRedirectToAppCallbackWithValues(t *testing.T) {
	a := &OAuth2AuthenticationApi{}
	assert.Equal(t, "ezbookkeeping://oauth2_callback?clientSessionId=abc&token=a+b%26c", a.redirectToAppCallbackWithValues(map[string][]string{
		"clientSessionId": {"abc"},
		"token":           {"a b&c"},
	}))
}
