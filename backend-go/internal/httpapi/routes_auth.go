package httpapi

import (
	"net/http"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/auth"
)

func (s *Server) registerAuth(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/register", s.postRegisterWeb)
	mux.HandleFunc("POST /api/auth/login", s.postLoginWeb)
	mux.HandleFunc("POST /api/auth/refresh", s.postRefreshWeb)
	mux.HandleFunc("POST /api/auth/logout", s.postLogoutWeb)
	mux.HandleFunc("POST /api/auth/password-reset/request", s.postPasswordResetRequest)
	mux.HandleFunc("POST /api/auth/password-reset/confirm", s.postPasswordResetConfirm)
	mux.HandleFunc("POST /api/auth/password", s.postChangePassword)
	mux.HandleFunc("POST /api/auth/mobile/register", s.postRegisterMobile)
	mux.HandleFunc("POST /api/auth/mobile/login", s.postLoginMobile)
	mux.HandleFunc("POST /api/auth/mobile/biometric-credentials", s.postBiometricCredential)
	mux.HandleFunc("POST /api/auth/mobile/biometric-login", s.postBiometricLogin)
	mux.HandleFunc("DELETE /api/auth/mobile/biometric-credentials/{credentialId}", s.deleteBiometricCredential)
	mux.HandleFunc("POST /api/auth/mobile/refresh", s.postRefreshMobile)
	mux.HandleFunc("POST /api/auth/mobile/logout", s.postLogoutMobile)
}

func (s *Server) postRegisterWeb(writer http.ResponseWriter, request *http.Request) {
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if !s.enforceAuthRateLimit(writer, request, "/api/auth/register", emailFromBody(body)) {
		return
	}
	input, err := auth.ParseRegisterBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	session, err := s.auth.Register(request.Context(), input, true)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	response, refreshToken := session.WithoutRefresh()
	setRefreshCookie(writer, refreshToken, s.cfg.JWTRefreshTTLSeconds, s.cfg.CookieSecure)
	s.ok(writer, http.StatusCreated, "User registered successfully", response)
}

func (s *Server) postLoginWeb(writer http.ResponseWriter, request *http.Request) {
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if !s.enforceAuthRateLimit(writer, request, "/api/auth/login", emailFromBody(body)) {
		return
	}
	input, err := auth.ParseLoginBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	session, err := s.auth.Login(request.Context(), input, true)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	response, refreshToken := session.WithoutRefresh()
	setRefreshCookie(writer, refreshToken, s.cfg.JWTRefreshTTLSeconds, s.cfg.CookieSecure)
	s.ok(writer, http.StatusOK, "Login successful", response)
}

func (s *Server) postRefreshWeb(writer http.ResponseWriter, request *http.Request) {
	token := refreshCookie(request)
	if token == "" {
		s.fail(writer, request, apperr.UnauthorizedWithMessage(auth.MessageRefreshRequired))
		return
	}
	session, err := s.auth.Refresh(request.Context(), token, true)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	response, refreshToken := session.WithoutRefresh()
	setRefreshCookie(writer, refreshToken, s.cfg.JWTRefreshTTLSeconds, s.cfg.CookieSecure)
	s.ok(writer, http.StatusOK, "Session refreshed successfully", response)
}

func (s *Server) postLogoutWeb(writer http.ResponseWriter, request *http.Request) {
	s.auth.Logout(request.Context(), bearer(request), refreshCookie(request))
	clearRefreshCookie(writer, s.cfg.CookieSecure)
	s.ok(writer, http.StatusOK, "Logout successful", nil)
}

func (s *Server) postPasswordResetRequest(writer http.ResponseWriter, request *http.Request) {
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if !s.enforceAuthRateLimit(writer, request, "/api/auth/password-reset/request", emailFromBody(body)) {
		return
	}
	email, err := auth.ParsePasswordResetRequestBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if err := s.auth.RequestPasswordReset(request.Context(), email); err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "If this email is registered, a password reset link has been sent", nil)
}

func (s *Server) postPasswordResetConfirm(writer http.ResponseWriter, request *http.Request) {
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if !s.enforceAuthRateLimit(writer, request, "/api/auth/password-reset/confirm", emailFromBody(body)) {
		return
	}
	input, err := auth.ParsePasswordResetConfirmBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if err := s.auth.ResetPassword(request.Context(), input.Token, input.NewPassword); err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Password reset successfully", nil)
}

func (s *Server) postChangePassword(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	input, err := auth.ParseChangePasswordBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if err := s.auth.ChangePassword(request.Context(), user, input.CurrentPassword, input.NewPassword); err != nil {
		s.fail(writer, request, err)
		return
	}
	s.auth.Logout(request.Context(), bearer(request), refreshCookie(request))
	clearRefreshCookie(writer, s.cfg.CookieSecure)
	s.ok(writer, http.StatusOK, "Password changed successfully. Sign in again to continue", nil)
}

func (s *Server) postRegisterMobile(writer http.ResponseWriter, request *http.Request) {
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if !s.enforceAuthRateLimit(writer, request, "/api/auth/mobile/register", emailFromBody(body)) {
		return
	}
	input, err := auth.ParseRegisterBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	session, err := s.auth.Register(request.Context(), input, true)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusCreated, "User registered successfully", session)
}

func (s *Server) postLoginMobile(writer http.ResponseWriter, request *http.Request) {
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if !s.enforceAuthRateLimit(writer, request, "/api/auth/mobile/login", emailFromBody(body)) {
		return
	}
	input, err := auth.ParseLoginBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	session, err := s.auth.Login(request.Context(), input, true)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Login successful", session)
}

func (s *Server) postBiometricCredential(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	credential, err := s.auth.CreateBiometricCredential(request.Context(), user)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Biometric credential created successfully", credential)
}

func (s *Server) postBiometricLogin(writer http.ResponseWriter, request *http.Request) {
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if !s.enforceAuthRateLimit(writer, request, "/api/auth/mobile/biometric-login", emailFromBody(body)) {
		return
	}
	input, err := auth.ParseBiometricLoginBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	session, err := s.auth.BiometricLogin(request.Context(), input, true)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Login successful", session)
}

func (s *Server) deleteBiometricCredential(writer http.ResponseWriter, request *http.Request) {
	if err := auth.ValidateCredentialIDParam(request.PathValue("credentialId")); err != nil {
		s.fail(writer, request, err)
		return
	}
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if err := s.auth.RevokeBiometricCredential(request.Context(), user, request.PathValue("credentialId")); err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Biometric credential revoked successfully", nil)
}

func (s *Server) postRefreshMobile(writer http.ResponseWriter, request *http.Request) {
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	token, err := auth.ParseMobileRefreshBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	session, err := s.auth.Refresh(request.Context(), token, true)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Session refreshed successfully", session)
}

func (s *Server) postLogoutMobile(writer http.ResponseWriter, request *http.Request) {
	var body any
	if request.Header.Get("Content-Type") != "" {
		decoded, err := readJSONBody(request)
		if err == nil {
			body = decoded
		}
	}
	s.auth.Logout(request.Context(), bearer(request), auth.MobileLogoutRefreshToken(body))
	s.ok(writer, http.StatusOK, "Logout successful", nil)
}
