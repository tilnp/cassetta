package api

import (
	"context"
	"net/http"
	"time"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/auth"
)

// Authenticator signs the admin in and out and resolves session cookies; services/auth implements it.
type Authenticator interface {
	SessionResolver
	Login(ctx context.Context, client, password, previous string) (auth.Issued, error)
	Logout(ctx context.Context, token string) error
	PasswordNeeded(ctx context.Context) (bool, error)
	SetFirstPassword(ctx context.Context, client, code, password string) (auth.Issued, error)
	ChangePassword(ctx context.Context, client, token, current, password string) (auth.Issued, error)
}

// sessionCookie is the Set-Cookie value for a session token (ADR-0015 amendment); maxAge < 0 clears the cookie.
// The browser may keep it for the absolute lifetime; the idle timeout is the server's to enforce.
func sessionCookie(secure bool, token string, maxAge int) string {
	c := http.Cookie{ //nolint:gosec // Secure follows CASSETTA_SECURE_COOKIES; off only for plain-HTTP setups
		Name: SessionCookieName(secure), Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	}
	return c.String()
}

func (s strictServer) GetSession(ctx context.Context, _ gen.GetSessionRequestObject) (gen.GetSessionResponseObject, error) {
	return gen.GetSession200JSONResponse{Role: sessionRole(access.RoleOf(ctx))}, nil
}

func sessionRole(r access.Role) gen.SessionRole {
	if r == access.Admin {
		return gen.Admin
	}
	return gen.Guest
}

// Login signs the admin in. The client key and the session cookie sent along come from the gate.
func (s strictServer) Login(ctx context.Context, req gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	if s.auth == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	is, err := s.auth.Login(ctx, clientKey(ctx), req.Body.Password, sessionToken(ctx))
	if err != nil {
		return nil, err
	}
	cookie := sessionCookie(s.secureCookies, is.Token, int(auth.AbsoluteTimeout/time.Second))
	return gen.Login200JSONResponse{
		Body:    gen.Session{Role: gen.Admin},
		Headers: gen.Login200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// ChangePassword replaces the admin's password and gives this browser the one session that is left. An error sets no cookie: the browser may have a
// newer one than the request came with.
func (s strictServer) ChangePassword(ctx context.Context, req gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	if s.auth == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	is, err := s.auth.ChangePassword(ctx, clientKey(ctx), sessionToken(ctx), req.Body.CurrentPassword, req.Body.NewPassword)
	if err != nil {
		return nil, err
	}
	cookie := sessionCookie(s.secureCookies, is.Token, int(auth.AbsoluteTimeout/time.Second))
	return gen.ChangePassword200JSONResponse{
		Body:    gen.Session{Role: gen.Admin},
		Headers: gen.ChangePassword200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// Logout ends the session the cookie names, if any, and clears the cookie; a guest gets the same 204.
func (s strictServer) Logout(ctx context.Context, _ gen.LogoutRequestObject) (gen.LogoutResponseObject, error) {
	if token := sessionToken(ctx); token != "" && s.auth != nil {
		if err := s.auth.Logout(ctx, token); err != nil {
			return nil, err
		}
	}
	cookie := sessionCookie(s.secureCookies, "", -1)
	return gen.Logout204Response{Headers: gen.Logout204ResponseHeaders{SetCookie: &cookie}}, nil
}
