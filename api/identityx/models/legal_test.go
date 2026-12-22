package models

import (
	"encoding/json"
	"testing"
)

func TestParseLegalVersion(t *testing.T) {
	for _, s := range []string{"1.0", "2.1", "12.34"} {
		v, err := ParseLegalVersion(s)
		if err != nil || v.String() != s {
			t.Errorf("ParseLegalVersion(%q) = %v, %v", s, v, err)
		}
	}
	for _, s := range []string{"", "1", "0.1", "1.", ".1", "1.0.0", "v1.0", "01.0", "1.00", "+1.0", "-1.0", "1.-1", " 1.0", "99999999999.0"} {
		v, err := ParseLegalVersion(s)
		if err == nil {
			t.Errorf("ParseLegalVersion(%q) = %v, want an error", s, v)
		}
	}
}

func TestLegalVersionOrderAndNext(t *testing.T) {
	first := LegalVersion{}.Next(LegalMajor)
	revised := first.Next(LegalRevision)
	second := revised.Next(LegalMajor)
	if first.String() != "1.0" || revised.String() != "1.1" || second.String() != "2.0" {
		t.Fatalf("got %s, %s, %s", first, revised, second)
	}
	if first.Compare(revised) >= 0 || revised.Compare(second) >= 0 || second.Compare(LegalVersion{Major: 2}) != 0 || second.Compare(first) <= 0 {
		t.Fatal("versions sort by major, then revision")
	}
}

func TestLegalVersionJSON(t *testing.T) {
	raw, err := json.Marshal(map[string]LegalVersion{"v": {Major: 2, Revision: 1}})
	if err != nil || string(raw) != `{"v":"2.1"}` {
		t.Fatalf("got %s, %v", raw, err)
	}
	var back map[string]LegalVersion
	err = json.Unmarshal(raw, &back)
	if err != nil || back["v"].String() != "2.1" {
		t.Fatalf("got %v, %v", back, err)
	}
}
