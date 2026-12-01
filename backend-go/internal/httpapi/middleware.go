package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
)

const (
	headerOrigin               = "Origin"
	headerAllowOrigin          = "Access-Control-Allow-Origin"
	headerAllowCredentials     = "Access-Control-Allow-Credentials"
	headerAllowMethods         = "Access-Control-Allow-Methods"
	headerAllowHeaders         = "Access-Control-Allow-Headers"
	headerVary                 = "Vary"
	corsAllowMethods           = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	corsAllowHeaders           = "Authorization, Content-Type, Accept"
	headerContentTypeOptions   = "X-Content-Type-Options"
	headerDNSPrefetchControl   = "X-DNS-Prefetch-Control"
	headerDownloadOptions      = "X-Download-Options"
	headerFrameOptions         = "X-Frame-Options"
	headerPermittedCrossDomain = "X-Permitted-Cross-Domain-Policies"
	headerXSSProtection        = "X-XSS-Protection"
	headerReferrerPolicy       = "Referrer-Policy"
	headerCrossOriginOpener    = "Cross-Origin-Opener-Policy"
	headerCrossOriginResource  = "Cross-Origin-Resource-Policy"
	headerOriginAgentCluster   = "Origin-Agent-Cluster"
)

func writeHelmetHeaders(writer http.ResponseWriter) {
	// @fastify/helmet with contentSecurityPolicy: false, strictTransportSecurity: false.
	writer.Header().Set(headerContentTypeOptions, "nosniff")
	writer.Header().Set(headerDNSPrefetchControl, "off")
	writer.Header().Set(headerDownloadOptions, "noopen")
	writer.Header().Set(headerFrameOptions, "SAMEORIGIN")
	writer.Header().Set(headerPermittedCrossDomain, "none")
	writer.Header().Set(headerXSSProtection, "0")
	writer.Header().Set(headerReferrerPolicy, "no-referrer")
	writer.Header().Set(headerCrossOriginOpener, "same-origin")
	writer.Header().Set(headerCrossOriginResource, "same-origin")
	writer.Header().Set(headerOriginAgentCluster, "?1")
}

func originAllowed(allowed []string, origin string) bool {
	for _, candidate := range allowed {
		if candidate == origin {
			return true
		}
	}
	return false
}

func applyCORS(writer http.ResponseWriter, request *http.Request, allowed []string) bool {
	if len(allowed) == 0 {
		return false
	}
	origin := request.Header.Get(headerOrigin)
	if origin == "" || !originAllowed(allowed, origin) {
		return false
	}
	header := writer.Header()
	header.Set(headerAllowOrigin, origin)
	header.Set(headerAllowCredentials, "true")
	header.Add(headerVary, headerOrigin)
	if request.Method == http.MethodOptions && request.Header.Get("Access-Control-Request-Method") != "" {
		header.Set(headerAllowMethods, corsAllowMethods)
		header.Set(headerAllowHeaders, corsAllowHeaders)
		return true
	}
	return false
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (recorder *statusRecorder) WriteHeader(status int) {
	recorder.status = status
	recorder.ResponseWriter.WriteHeader(status)
}

func (recorder *statusRecorder) Write(body []byte) (int, error) {
	if recorder.status == 0 {
		recorder.status = http.StatusOK
	}
	return recorder.ResponseWriter.Write(body)
}

func wrapMiddleware(next http.Handler, allowedOrigins []string, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				if logger != nil {
					logger.ErrorContext(request.Context(), "panic", "panic", recovered, "stack", string(debug.Stack()))
				}
				writeJSON(writer, http.StatusInternalServerError, domain.Fail(apperr.MessageUnexpected))
			}
		}()
		writeHelmetHeaders(writer)
		if applyCORS(writer, request, allowedOrigins) {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: writer, status: 0}
		next.ServeHTTP(recorder, request)
		if logger == nil {
			return
		}
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		logger.InfoContext(request.Context(), "request",
			"method", request.Method,
			"path", request.URL.Path,
			"status", status,
			"duration_ms", time.Since(started).Milliseconds(),
			"ip", clientIP(request),
		)
	})
}
