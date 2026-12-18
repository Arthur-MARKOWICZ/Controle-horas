package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/auth"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/config"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/files"
	"controle-horas/backend-go/internal/history"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/holidays"
	"controle-horas/backend-go/internal/justifications"
	"controle-horas/backend-go/internal/mail"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/users"
	"controle-horas/backend-go/internal/vacations"
	"controle-horas/backend-go/internal/worklogs"
)

const holidayCountryCode = "BR"

const (
	messageEntryRegistered  = "Entry registered successfully"
	messagePauseRegistered  = "Pause registered successfully"
	messageLunchRegistered  = "Lunch registered successfully"
	messageResumeRegistered = "Resume registered successfully"
	messageExitRegistered   = "Exit registered successfully"
)

var workLogSuccessMessage = map[worklogs.Action]string{
	worklogs.ActionEntry:  messageEntryRegistered,
	worklogs.ActionPause:  messagePauseRegistered,
	worklogs.ActionLunch:  messageLunchRegistered,
	worklogs.ActionResume: messageResumeRegistered,
	worklogs.ActionExit:   messageExitRegistered,
}

var (
	_ files.UserFinder     = (*users.Repository)(nil)
	_ files.AccessChecker  = (*users.Service)(nil)
	_ users.SessionRevoker = (*auth.Repository)(nil)
)

// Options ports BuildOptions of app.ts.
type Options struct {
	Clock           clock.Clock
	Logger          *slog.Logger
	HolidayProvider holidays.Provider
}

// Server is the HTTP adapter (port of buildApp in app.ts).
type Server struct {
	cfg            config.Config
	pool           *pgxpool.Pool
	auth           *auth.Service
	users          *users.Service
	workLogs       *worklogs.Service
	history        *history.Service
	justifications *justifications.Service
	vacations      *vacations.Service
	files          *files.Service
	holidays       *holidays.Service
	logger         *slog.Logger
	handler        http.Handler
	authLimiter    *limiter
	holidayLimiter *limiter
}

// New ports buildApp: repositories, services and the ServeMux.
func New(cfg config.Config, pool *pgxpool.Pool, options Options) (*Server, error) {
	clk := options.Clock
	if clk == nil {
		clk = clock.System{}
	}
	logger := options.Logger

	var emailSender auth.PasswordResetEmailSender
	if cfg.SMTPURL != nil && cfg.SMTPFrom != nil {
		sender, err := mail.NewSMTPPasswordResetSender(*cfg.SMTPURL, *cfg.SMTPFrom)
		if err != nil {
			return nil, err
		}
		emailSender = sender
	}
	publicAppURL := ""
	if cfg.PublicAppURL != nil {
		publicAppURL = *cfg.PublicAppURL
	}

	userRepo := users.NewRepository(pool)
	workLogRepo := worklogs.NewRepository(pool)
	authRepo := auth.NewRepository(pool)
	holidayRepo := holidays.NewRepository(pool)

	userService := users.NewService(userRepo, authRepo, cfg.BcryptRounds)
	authService := auth.NewService(authRepo, userRepo, userService, clk, auth.Options{
		AccessSecret:      cfg.JWTAccessSecret,
		RefreshSecret:     cfg.JWTRefreshSecret,
		AccessTTLSeconds:  cfg.JWTAccessTTLSeconds,
		RefreshTTLSeconds: cfg.JWTRefreshTTLSeconds,
		BcryptRounds:      cfg.BcryptRounds,
		EmailSender:       emailSender,
		PublicAppURL:      publicAppURL,
	})

	provider := options.HolidayProvider
	if provider == nil {
		provider = holidays.NewNagerProvider(cfg.NagerBaseURL, time.Duration(cfg.NagerTimeoutMs)*time.Millisecond)
	}
	holidaySync := holidays.NewSyncService(holidayRepo, provider, clk, logger)
	organizations := holidays.NewOrganizationResolver(userRepo)
	holidayService := holidays.NewService(holidayRepo, userRepo, userService, organizations, holidaySync, holidayCountryCode)

	workTime := worklogs.NewWorkTime(timeutil.SaoPaulo)
	// Approved vacations are days off of one user, so every calculation sees them next to the holidays.
	vacationService := vacations.NewService(vacations.NewRepository(pool), userService, clk, timeutil.SaoPaulo)
	holidayService.ShowAlso(vacationService)
	daysOff := holidaycal.Merge(holidayService, vacationService)

	workLogService := worklogs.NewService(workLogRepo, workTime, clk, daysOff)
	historyService := history.NewService(workLogRepo, workTime, clk, daysOff)
	justificationService := justifications.NewService(justifications.NewRepository(pool), userService, workLogRepo, workTime, daysOff, clk)
	fileService := files.NewService(userRepo, userService, workLogRepo, historyService, workTime.Location())

	now := func() time.Time { return clk.Now() }
	server := &Server{
		cfg:            cfg,
		pool:           pool,
		auth:           authService,
		users:          userService,
		workLogs:       workLogService,
		history:        historyService,
		justifications: justificationService,
		vacations:      vacationService,
		files:          fileService,
		holidays:       holidayService,
		logger:         logger,
		authLimiter:    newLimiter(10, 15*time.Minute, now),
		holidayLimiter: newLimiter(cfg.HolidaySyncRateLimitPerMinute, time.Minute, now),
	}
	server.handler = wrapMiddleware(server.mux(), cfg.CORSAllowedOrigins, logger)
	return server, nil
}

// Handler is the http.Handler to mount on http.Server.
func (s *Server) Handler() http.Handler { return s }

func (s *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.handler.ServeHTTP(writer, request)
}

func (s *Server) mux() http.Handler {
	mux := http.NewServeMux()
	s.registerHealth(mux)
	s.registerOpenAPI(mux)
	s.registerAuth(mux)
	s.registerUsers(mux)
	s.registerWorkLogs(mux)
	s.registerHistory(mux)
	s.registerJustifications(mux)
	s.registerVacations(mux)
	s.registerHolidays(mux)
	s.registerFiles(mux)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, pattern := mux.Handler(request)
		if pattern == "" || !patternAllowsMethod(pattern, request.Method) {
			s.fail(writer, request, errRouteNotFound(request.Method, request.URL.RequestURI()))
			return
		}
		mux.ServeHTTP(writer, request)
	})
}

func patternAllowsMethod(pattern, method string) bool {
	if method == http.MethodHead {
		method = http.MethodGet
	}
	space := strings.IndexByte(pattern, ' ')
	if space < 0 {
		return true
	}
	return pattern[:space] == method
}

func (s *Server) fail(writer http.ResponseWriter, request *http.Request, err error) {
	writeError(writer, request, s.logger, err)
}

func (s *Server) ok(writer http.ResponseWriter, status int, message string, data any) {
	writeOK(writer, status, message, data)
}

func (s *Server) authenticate(request *http.Request) (domain.User, error) {
	token := bearer(request)
	if token == "" {
		return domain.User{}, apperr.Unauthorized()
	}
	claims, err := s.auth.VerifyAccess(token)
	if err != nil {
		return domain.User{}, err
	}
	user, err := s.users.ByID(request.Context(), claims.Subject)
	if err != nil {
		return domain.User{}, err
	}
	return s.auth.RequireActive(user)
}

func (s *Server) actor(request *http.Request) (domain.User, error) {
	return s.authenticate(request)
}

func (s *Server) enforceAuthRateLimit(writer http.ResponseWriter, request *http.Request, routeURL, email string) bool {
	ok, retry := s.authLimiter.allow(authLimitKey(clientIP(request), routeURL, email))
	if ok {
		return true
	}
	writer.Header().Set("Retry-After", retryAfterSeconds(retry))
	s.fail(writer, request, errRateLimited(msShort(retry)))
	return false
}

func (s *Server) enforceHolidayRateLimit(writer http.ResponseWriter, request *http.Request) bool {
	ok, retry := s.holidayLimiter.allow(clientIP(request))
	if ok {
		return true
	}
	writer.Header().Set("Retry-After", retryAfterSeconds(retry))
	s.fail(writer, request, errRateLimited(msShort(retry)))
	return false
}

func retryAfterSeconds(retry time.Duration) string {
	seconds := int(retry.Round(time.Second) / time.Second)
	if retry > 0 && seconds < 1 {
		seconds = 1
	}
	return strconv.Itoa(seconds)
}
