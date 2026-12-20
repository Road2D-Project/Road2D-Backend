package share

import (
	"encoding/json"
	"testing"
)

func TestOptionalTracksMissingNullEmptyAndTypedValues(t *testing.T) {
	for _, tc := range []struct {
		body            string
		present, isNull bool
		value           string
	}{
		{`{}`, false, false, ""},
		{`{"bio":null}`, true, true, ""},
		{`{"bio":""}`, true, false, ""},
		{`{"bio":"hello"}`, true, false, "hello"},
	} {
		var in struct {
			Bio Optional[string] `json:"bio"`
		}
		if err := json.Unmarshal([]byte(tc.body), &in); err != nil {
			t.Fatal(err)
		}
		if in.Bio.Present != tc.present || in.Bio.Null != tc.isNull || in.Bio.Value != tc.value {
			t.Fatalf("%s: %+v", tc.body, in.Bio)
		}
	}
	var value Optional[string]
	if err := json.Unmarshal([]byte(`"previous"`), &value); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`null`), &value); err != nil || !value.Null || value.Value != "" {
		t.Fatalf("null retained old content: %+v, %v", value, err)
	}
	for _, raw := range []string{`123`, `true`, `[]`, `{}`} {
		if err := json.Unmarshal([]byte(raw), &value); err == nil {
			t.Fatalf("accepted a non-string: %s", raw)
		}
	}
}
