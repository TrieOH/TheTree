package models

import "time"

// @ What closing your account does, and what keeps you from it.
type Closing struct {
	// @ Names of the organizations you own. Hand them over or delete them first.
	Organizations []string `json:"organizations"`
	// @ Names of the namespaces that go with your account, with all their forms.
	Namespaces []string `json:"namespaces"`
	// @ Names of your own forms, which go with your account.
	Forms []string `json:"forms"`
	// @ When all of it is erased. Signing in before that brings it back.
	ErasedAt time.Time `json:"erased_at"`
}
