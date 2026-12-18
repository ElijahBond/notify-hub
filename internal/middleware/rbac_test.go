package middleware

import (
	"net/http"
	"net/http/httptest"
	"notifyhub/internal/user"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestRBACMiddleware(t *testing.T) {
	tests := []struct {
		name         string
		allowedRoles []user.Role
		currentUser  *user.CurrentUser
		wantStatus   int
		wantNext     bool
	}{
		{
			name:         "Admin allowed",
			allowedRoles: []user.Role{user.Admin},
			currentUser:  &user.CurrentUser{Role: user.Admin},
			wantStatus:   http.StatusOK,
			wantNext:     true,
		},
		{
			name:         "Demo forbidden",
			allowedRoles: []user.Role{user.Admin},
			currentUser:  &user.CurrentUser{Role: user.Demo},
			wantStatus:   http.StatusForbidden,
			wantNext:     false,
		},
		{
			name:         "Full allowed",
			allowedRoles: []user.Role{user.Admin, user.Full},
			currentUser:  &user.CurrentUser{Role: user.Full},
			wantStatus:   http.StatusOK,
			wantNext:     true,
		},
		{
			name:         "Demo forbidden multiple roles",
			allowedRoles: []user.Role{user.Admin, user.Full},
			currentUser:  &user.CurrentUser{Role: user.Demo},
			wantStatus:   http.StatusForbidden,
			wantNext:     false,
		},
		{
			name:         "Empty allowed roles",
			allowedRoles: []user.Role{},
			currentUser:  &user.CurrentUser{Role: user.Admin},
			wantStatus:   http.StatusForbidden,
			wantNext:     false,
		},
		{
			name:         "Missing user",
			allowedRoles: []user.Role{user.Admin},
			currentUser:  nil,
			wantStatus:   http.StatusInternalServerError,
			wantNext:     false,
		},
	}

	e := echo.New()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			resp := httptest.NewRecorder()

			c := e.NewContext(req, resp)

			if tt.currentUser != nil {
				c.Set(user.CurrentUserKey, tt.currentUser)
			}

			nextCalled := false
			next := echo.HandlerFunc(func(c *echo.Context) error {
				nextCalled = true
				return c.NoContent(http.StatusOK)
			})

			mwFunc := RequireRole(tt.allowedRoles...)
			handler := mwFunc(next)
			err := handler(c)

			if err != nil {
				e.HTTPErrorHandler(c, err)
			}

			if resp.Code != tt.wantStatus {
				t.Errorf("status: want %d, got %d", tt.wantStatus, resp.Code)
			}

			if nextCalled != tt.wantNext {
				t.Errorf("nextCalled: want %t, got %t", tt.wantNext, nextCalled)
			}
		})
	}
}
