package crypto

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestSealAndFingerprint(t *testing.T) {
	v, err := NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	token := map[string]string{"access_token": "secret-token"}
	sealed, err := v.Seal(token)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("secret-token")) {
		t.Error("the token is readable")
	}
	old, _ := json.Marshal(token)
	for name, stored := range map[string]json.RawMessage{"sealed": sealed, "from before": old} {
		var got map[string]string
		err = v.Open(stored, &got)
		if err != nil || got["access_token"] != "secret-token" {
			t.Errorf("%s: got %v, %v", name, got, err)
		}
	}

	other, _ := NewVault(strings.Repeat("cd", 32))
	err = other.Open(sealed, &map[string]string{})
	if err == nil {
		t.Error("another key opened it")
	}
	_, err = NewVault("short")
	if err == nil {
		t.Error("a bad key was accepted")
	}
}
