package session

import (
	"testing"

	"x-ui/database/model"
)

func TestLoginUserFromSessionAcceptsCurrentAndLegacyValues(t *testing.T) {
	want := model.User{Id: 7, Username: "admin"}

	if got := loginUserFromSession(want); got == nil || *got != want {
		t.Fatalf("value session = %#v, want %#v", got, want)
	}
	if got := loginUserFromSession(&want); got == nil || *got != want {
		t.Fatalf("pointer session = %#v, want %#v", got, want)
	}
}

func TestLoginUserFromSessionRejectsInvalidValues(t *testing.T) {
	for _, value := range []interface{}{nil, (*model.User)(nil), "stale-cookie", 42} {
		if got := loginUserFromSession(value); got != nil {
			t.Errorf("loginUserFromSession(%#v) = %#v, want nil", value, got)
		}
	}
}
