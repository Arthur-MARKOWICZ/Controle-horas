package httpapi

import (
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/files"
	"controle-horas/backend-go/internal/history"
	"controle-horas/backend-go/internal/validation"
)

// Fastify bodyLimit: 2 MiB + 64 KiB.
const jsonBodyLimit = 2*1024*1024 + 64*1024

const refreshCookieName = "refresh_token"
const refreshCookiePath = "/api/auth"

func bearer(request *http.Request) string {
	header := request.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(header[len("Bearer "):])
}

func clientIP(request *http.Request) string {
	if forwarded := request.Header.Get("X-Forwarded-For"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return request.RemoteAddr
	}
	return host
}

func emailFromBody(body any) string {
	object, _ := body.(map[string]any)
	email, _ := object["email"].(string)
	return strings.ToLower(validation.TrimSpace(email))
}

func readJSONBody(request *http.Request) (any, error) {
	contentType := request.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if mediaType != "application/json" {
		return nil, errUnsupportedMedia(mediaType)
	}
	if request.Body == nil {
		return nil, statusError{status: http.StatusBadRequest, message: messageEmptyJSONBody}
	}
	limited := http.MaxBytesReader(nil, request.Body, jsonBodyLimit)
	raw, err := io.ReadAll(limited)
	if err != nil {
		if errorsIsMaxBytes(err) {
			return nil, errTooLarge()
		}
		return nil, err
	}
	if len(raw) == 0 {
		return nil, statusError{status: http.StatusBadRequest, message: messageEmptyJSONBody}
	}
	var body any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	return body, nil
}

func errorsIsMaxBytes(err error) bool {
	if _, ok := err.(*http.MaxBytesError); ok {
		return true
	}
	return err != nil && strings.Contains(err.Error(), "http: request body too large")
}

func optionalQuery(request *http.Request, name string) *string {
	values := rawQuery(request)[name]
	if len(values) == 0 {
		return nil
	}
	value := values[len(values)-1]
	return &value
}

func queryObject(request *http.Request) map[string]any {
	object := map[string]any{}
	for name, values := range rawQuery(request) {
		if len(values) == 0 {
			continue
		}
		object[name] = values[len(values)-1]
	}
	return object
}

// rawQuery parses like Node's querystring: '&' only. net/url.ParseQuery (used by Request.URL.Query)
// discards pairs that contain ';' (Go 1.17+), which would skip Fastify's "1;SELECT" pagination check.
func rawQuery(request *http.Request) url.Values {
	values := url.Values{}
	raw := request.URL.RawQuery
	if raw == "" {
		return values
	}
	for _, pair := range strings.Split(raw, "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		key, err := url.QueryUnescape(key)
		if err != nil {
			continue
		}
		value, err = url.QueryUnescape(value)
		if err != nil {
			continue
		}
		values.Add(key, value)
	}
	return values
}

func integerQuery(request *http.Request, name string, fallback int) (int, error) {
	return history.IntegerQuery(optionalQuery(request, name), fallback)
}

func historyRange(request *http.Request) (start, end string, limit, offset int, err error) {
	start = lastQuery(request, "startDate")
	end = lastQuery(request, "endDate")
	limit, err = integerQuery(request, "limit", history.DefaultLimit)
	if err != nil {
		return "", "", 0, 0, err
	}
	offset, err = integerQuery(request, "offset", 0)
	return start, end, limit, offset, err
}

func lastQuery(request *http.Request, name string) string {
	values := rawQuery(request)[name]
	if len(values) == 0 {
		return ""
	}
	return values[len(values)-1]
}

func readImportFile(request *http.Request) (filename string, content []byte, err error) {
	request.Body = http.MaxBytesReader(nil, request.Body, int64(files.MaxFileBytes)+64*1024)
	if err := request.ParseMultipartForm(int64(files.MaxFileBytes) + 64*1024); err != nil {
		if errorsIsMaxBytes(err) || strings.Contains(strings.ToLower(err.Error()), "too large") {
			return "", nil, errTooLarge()
		}
		return "", nil, apperr.Validation(files.MessageFileRequired)
	}
	if request.MultipartForm == nil || len(request.MultipartForm.File) == 0 {
		return "", nil, apperr.Validation(files.MessageFileRequired)
	}
	var opened io.ReadCloser
	var name string
	count := 0
	for _, headers := range request.MultipartForm.File {
		for _, header := range headers {
			count++
			if opened != nil {
				continue
			}
			file, openErr := header.Open()
			if openErr != nil {
				return "", nil, openErr
			}
			opened = file
			name = header.Filename
		}
	}
	if opened == nil {
		return "", nil, apperr.Validation(files.MessageFileRequired)
	}
	defer opened.Close()
	if count > 1 {
		return "", nil, apperr.Validation(files.MessageFileRequired)
	}
	limited := io.LimitReader(opened, int64(files.MaxFileBytes)+1)
	content, err = io.ReadAll(limited)
	if err != nil {
		return "", nil, err
	}
	if len(content) > files.MaxFileBytes {
		return "", nil, errTooLarge()
	}
	return name, content, nil
}

func setRefreshCookie(writer http.ResponseWriter, token string, maxAge int, secure bool) {
	cookie := &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     refreshCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	}
	writer.Header().Add("Set-Cookie", cookie.String())
}

func clearRefreshCookie(writer http.ResponseWriter, secure bool) {
	cookie := &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	}
	writer.Header().Add("Set-Cookie", cookie.String())
}

func refreshCookie(request *http.Request) string {
	cookie, err := request.Cookie(refreshCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
