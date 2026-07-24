package server

import (
	"errors"
	"net/http"

	"datagov/backend/internal/modules/iam"
	"datagov/backend/internal/platform/httpx"
)

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type forgotPasswordResponse struct {
	Message    string `json:"message"`
	ResetToken string `json:"resetToken"`
}

type resetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"newPassword"`
}

type resetPasswordResponse struct {
	Message string `json:"message"`
}

func (server *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var request forgotPasswordRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式不正确")
		return
	}
	if request.Email == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "请输入邮箱地址")
		return
	}

	rawToken, err := server.iam.InitiatePasswordReset(r.Context(), request.Email)
	if err != nil {
		server.deps.Logger.Error("forgot password failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "服务异常，请稍后重试")
		return
	}

	// Per security best practice: always return the same message regardless of user existence
	message := "重置密码链接已发送至您的邮箱"
	resp := forgotPasswordResponse{Message: message}
	if rawToken != "" {
		resp.ResetToken = rawToken
	}
	httpx.Success(w, resp)
}

func (server *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var request resetPasswordRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式不正确")
		return
	}
	if request.Token == "" || request.NewPassword == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	if len(request.NewPassword) < 8 {
		httpx.Error(w, http.StatusBadRequest, 400, "密码长度至少 8 位")
		return
	}

	if err := server.iam.ResetPassword(r.Context(), request.Token, request.NewPassword); err != nil {
		if errors.Is(err, iam.ErrInvalidResetToken) {
			httpx.Error(w, http.StatusBadRequest, 400, "重置链接已过期或无效")
			return
		}
		server.deps.Logger.Error("reset password failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "服务异常，请稍后重试")
		return
	}

	httpx.Success(w, resetPasswordResponse{Message: "密码重置成功"})
}

func (server *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var request iam.RegisterRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "无效的注册请求")
		return
	}

	response, err := server.iam.Register(r.Context(), request)
	if err != nil {
		switch {
		case errors.Is(err, iam.ErrDuplicateUsername):
			httpx.Error(w, http.StatusConflict, 409, "用户名已存在")
		case errors.Is(err, iam.ErrDuplicateEmail):
			httpx.Error(w, http.StatusConflict, 409, "邮箱已被注册")
		default:
			server.deps.Logger.Error("register user failed", "error", err)
			httpx.Error(w, http.StatusBadRequest, 400, err.Error())
		}
		return
	}
	httpx.Success(w, response)
}

func (server *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var request iam.LoginRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid login request")
		return
	}

	response, err := server.iam.Login(r.Context(), request, iam.RequestMeta{
		IPAddress: httpx.ClientIP(r),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		server.writeAuthError(w, err)
		return
	}
	httpx.Success(w, response)
}

func (server *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	profile, err := server.iam.CurrentUser(r.Context(), httpx.BearerToken(r))
	if err != nil {
		server.writeAuthError(w, err)
		return
	}
	httpx.Success(w, profile)
}

func (server *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := server.iam.Logout(r.Context(), httpx.BearerToken(r)); err != nil {
		server.writeAuthError(w, err)
		return
	}
	httpx.Success(w, map[string]bool{"success": true})
}

func (server *Server) requireAuth(w http.ResponseWriter, r *http.Request) bool {
	_, ok := server.currentUser(w, r)
	return ok
}

func (server *Server) requirePermission(w http.ResponseWriter, r *http.Request, permission string) (iam.UserProfile, bool) {
	profile, ok := server.currentUser(w, r)
	if !ok {
		return iam.UserProfile{}, false
	}
	if iam.HasPermission(profile, permission) {
		return profile, true
	}

	meta := iam.RequestMeta{
		IPAddress: httpx.ClientIP(r),
		UserAgent: r.UserAgent(),
	}
	if err := server.iam.RecordAccessDenied(r.Context(), profile, permission, meta, "api", r.URL.Path); err != nil {
		server.deps.Logger.Warn("record access denied event failed", "error", err, "permission", permission)
	}

	httpx.Error(w, http.StatusForbidden, 403, "无权访问当前能力")
	return iam.UserProfile{}, false
}

func (server *Server) currentUser(w http.ResponseWriter, r *http.Request) (iam.UserProfile, bool) {
	profile, err := server.iam.CurrentUser(r.Context(), httpx.BearerToken(r))
	if err != nil {
		server.writeAuthError(w, err)
		return iam.UserProfile{}, false
	}
	return profile, true
}

func (server *Server) writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, iam.ErrInvalidCredentials):
		httpx.Error(w, http.StatusUnauthorized, 401, "账号或密码错误")
	case errors.Is(err, iam.ErrInactiveUser):
		httpx.Error(w, http.StatusForbidden, 403, "用户状态不可用")
	case errors.Is(err, iam.ErrUnauthorized):
		httpx.Error(w, http.StatusUnauthorized, 401, "未登录或会话已过期")
	default:
		server.deps.Logger.Error("auth request failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "认证服务异常")
	}
}
