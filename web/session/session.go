package session

import (
	"encoding/gob"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"x-ui/database/model"
)

const (
	loginUser = "LOGIN_USER"
)

func init() {
	gob.Register(model.User{})
}

func SetLoginUser(c *gin.Context, user *model.User) error {
	if user == nil {
		return nil
	}
	s := sessions.Default(c)
	// Store a concrete value so the cookie's gob payload is stable across
	// pointer/value representations used by older panel builds.
	s.Set(loginUser, *user)
	return s.Save()
}

// loginUserFromSession accepts both the current value representation and
// the pointer representation found in some legacy sessions. Invalid or
// expired session payloads are treated as logged out, never as a panic.
func loginUserFromSession(obj interface{}) *model.User {
	switch user := obj.(type) {
	case model.User:
		return &user
	case *model.User:
		if user != nil {
			return user
		}
	}
	return nil
}

func GetLoginUser(c *gin.Context) *model.User {
	s := sessions.Default(c)
	obj := s.Get(loginUser)
	user := loginUserFromSession(obj)
	if obj != nil && user == nil {
		// Discard an incompatible legacy cookie and let the browser sign in
		// again. Do not let a stale session take down protected pages.
		s.Delete(loginUser)
		_ = s.Save()
	}
	return user
}

func IsLogin(c *gin.Context) bool {
	return GetLoginUser(c) != nil
}

func ClearSession(c *gin.Context) {
	s := sessions.Default(c)
	s.Clear()
	s.Options(sessions.Options{
		Path:   "/",
		MaxAge: -1,
	})
	s.Save()
}
