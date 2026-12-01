// Package users ports backend/src/modules/users/user-service.ts and
// backend/src/database/repositories/user-repository.ts, plus the request validation of the user routes.
package users

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
)

// Messages identical to user-service.ts.
const (
	MessageUserNotFound          = "User not found"
	MessageEmailRegistered       = "Email is already registered"
	MessageNoAccess              = "You do not have permission to access this user"
	MessageCannotManageUsers     = "You do not have permission to manage users"
	MessageCreateRequiredFields  = "Email, password and role are required"
	MessageInvalidRole           = "Invalid role. Allowed values: ADMIN, MANAGER, USER"
	MessageManagersCreateUsers   = "Managers can only create common users"
	MessageInvalidManagerRole    = "Assigned manager must have MANAGER or ADMIN role"
	MessageOnlyAdminsChangeEmail = "Only administrators can change user email addresses"
	MessageOnlyAdminsChangeRole  = "Only administrators can change user roles"
	MessageOwnManager            = "A user cannot be their own manager"
	MessageOnlyAdminsAssign      = "Only administrators can assign managers"
	MessageAdminWithoutManager   = "Administrators cannot have a manager"
	MessageTimeFormat            = "Time must use HH:mm format"
	MessageTimeValid             = "Time must be valid"
	MessageLunchDuration         = "Lunch duration must be between 0 and 240 minutes"
	MessageInvalidWorkDay        = "Work days contain an invalid value"
	MessageScheduleRequired      = "Entry, exit and at least one work day are required"
	MessageExitAfterEntry        = "Standard exit time must be after standard entry time"
	MessageWorkloadRange         = "Daily workload must be between 1 and 1440 minutes after lunch"
	MessageOnlyAdminsDeactivate  = "Only administrators can deactivate users"
	MessageOnlyAdminsReactivate  = "Only administrators can reactivate users"
	MessageCannotDeactivateSelf  = "You cannot deactivate your own account"
	MessageAlreadyDeactivated    = "User is already deactivated"
	MessageAlreadyActive         = "User is already active"
	MessageReassignTeam          = "Reassign this user team before deactivating"
	MessageManagerDeactivated    = "Assigned manager is deactivated"
	MessageUserDeactivated       = "User deactivated successfully"
	MessageUserReactivated       = "User reactivated successfully"
)

const (
	maxLunchMinutes    = 240
	maxWorkloadMinutes = 1_440
	// BcryptMaxBytes is where bcryptjs silently truncates the password; golang.org/x/crypto/bcrypt
	// rejects longer input instead, so passwords are truncated here to keep both stacks compatible.
	BcryptMaxBytes = 72
)

// Store is what Service needs from the repository (*Repository implements it).
type Store interface {
	FindUserByEmail(ctx context.Context, email string) (*domain.User, error)
	FindUserByID(ctx context.Context, id string) (*domain.User, error)
	EmailExists(ctx context.Context, email string) (bool, error)
	CreateUser(ctx context.Context, input NewUser) (domain.User, error)
	SaveUser(ctx context.Context, user domain.User) (domain.User, error)
	ListCreatedSubtree(ctx context.Context, rootID string) ([]domain.User, error)
	ListManagerTeam(ctx context.Context, managerID string) ([]domain.User, error)
	IsInCreatedSubtree(ctx context.Context, rootID, targetID string) (bool, error)
	SetDeactivated(ctx context.Context, id string, deactivated bool) (domain.User, error)
	CountActiveDirectReports(ctx context.Context, managerID string) (int, error)
}

var _ Store = (*Repository)(nil)

// SessionRevoker is the part of AuthRepository UserService uses (authRepository in TS);
// declared here so users does not import auth.
type SessionRevoker interface {
	RevokeAllRefreshTokens(ctx context.Context, userID string) error
	RevokeAllBiometricCredentials(ctx context.Context, userID string) error
	RevokeAllPasswordResetTokens(ctx context.Context, userID string) error
}

// Service ports UserService.
type Service struct {
	users        Store
	sessions     SessionRevoker
	bcryptRounds int
}

func NewService(users Store, sessions SessionRevoker, bcryptRounds int) *Service {
	return &Service{users: users, sessions: sessions, bcryptRounds: bcryptRounds}
}

// CurrentUserResponse is the body of GET /api/users/me.
type CurrentUserResponse struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Email string          `json:"email"`
	Role  domain.UserRole `json:"role"`
}

// UserResponse is UserService.response().
type UserResponse struct {
	ID                   string           `json:"id"`
	Name                 string           `json:"name"`
	Email                string           `json:"email"`
	Role                 domain.UserRole  `json:"role"`
	ManagerID            *string          `json:"managerId"`
	ManagerName          *string          `json:"managerName"`
	CreatedByID          *string          `json:"createdById"`
	WorkStartDate        *string          `json:"workStartDate"`
	DailyWorkloadMinutes int              `json:"dailyWorkloadMinutes"`
	StandardEntryTime    *string          `json:"standardEntryTime"`
	StandardExitTime     *string          `json:"standardExitTime"`
	LunchEnabled         bool             `json:"lunchEnabled"`
	LunchDurationMinutes int              `json:"lunchDurationMinutes"`
	WorkDays             []domain.WorkDay `json:"workDays"`
	DeactivatedAt        *string          `json:"deactivatedAt"`
}

// ScheduleResponse is UserService.scheduleResponse(): response() without the identity fields.
type ScheduleResponse struct {
	WorkStartDate        *string          `json:"workStartDate"`
	DailyWorkloadMinutes int              `json:"dailyWorkloadMinutes"`
	StandardEntryTime    *string          `json:"standardEntryTime"`
	StandardExitTime     *string          `json:"standardExitTime"`
	LunchEnabled         bool             `json:"lunchEnabled"`
	LunchDurationMinutes int              `json:"lunchDurationMinutes"`
	WorkDays             []domain.WorkDay `json:"workDays"`
}

// ToResponse is UserService.response().
func ToResponse(user domain.User) UserResponse {
	workDays := user.WorkDays
	if workDays == nil {
		workDays = []domain.WorkDay{}
	}
	return UserResponse{
		ID: user.ID, Name: user.Name, Email: user.Email, Role: user.Role,
		ManagerID: user.ManagerID, ManagerName: user.ManagerName, CreatedByID: user.CreatedByID,
		WorkStartDate: user.WorkStartDate, DailyWorkloadMinutes: user.DailyWorkloadMinutes,
		StandardEntryTime: user.StandardEntryTime, StandardExitTime: user.StandardExitTime,
		LunchEnabled: user.LunchEnabled, LunchDurationMinutes: user.LunchDurationMinutes, WorkDays: workDays,
		DeactivatedAt: domain.ISOPtr(user.DeactivatedAt),
	}
}

// ToScheduleResponse is UserService.scheduleResponse().
func ToScheduleResponse(user domain.User) ScheduleResponse {
	response := ToResponse(user)
	return ScheduleResponse{
		WorkStartDate: response.WorkStartDate, DailyWorkloadMinutes: response.DailyWorkloadMinutes,
		StandardEntryTime: response.StandardEntryTime, StandardExitTime: response.StandardExitTime,
		LunchEnabled: response.LunchEnabled, LunchDurationMinutes: response.LunchDurationMinutes,
		WorkDays: response.WorkDays,
	}
}

// NormalizeEmail is email.trim().toLowerCase().
func NormalizeEmail(email string) string { return strings.ToLower(TrimSpace(email)) }

// HashPassword is bcrypt.hash(password, rounds) as done by bcryptjs (input truncated to 72 bytes).
func HashPassword(password string, rounds int) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(bcryptInput(password), rounds)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// PasswordMatches is bcrypt.compare(password, hash); a malformed hash is simply a mismatch.
func PasswordMatches(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), bcryptInput(password)) == nil
}

func bcryptInput(password string) []byte {
	bytes := []byte(password)
	if len(bytes) > BcryptMaxBytes {
		bytes = bytes[:BcryptMaxBytes]
	}
	return bytes
}

// ByEmail ports byEmail.
func (s *Service) ByEmail(ctx context.Context, email string) (domain.User, error) {
	user, err := s.users.FindUserByEmail(ctx, NormalizeEmail(email))
	if err != nil {
		return domain.User{}, err
	}
	if user == nil {
		return domain.User{}, apperr.NotFound(MessageUserNotFound)
	}
	return *user, nil
}

// ByID ports byId.
func (s *Service) ByID(ctx context.Context, id string) (domain.User, error) {
	user, err := s.users.FindUserByID(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	if user == nil {
		return domain.User{}, apperr.NotFound(MessageUserNotFound)
	}
	return *user, nil
}

// CurrentUser ports currentUser.
func (s *Service) CurrentUser(user domain.User) CurrentUserResponse {
	return CurrentUserResponse{ID: user.ID, Name: user.Name, Email: user.Email, Role: user.Role}
}

var timeOfDay = regexp.MustCompile(`^(\d{2}):(\d{2})(?::\d{2})?$`)

func timeMinutes(value string) (int, error) {
	match := timeOfDay.FindStringSubmatch(value)
	if match == nil {
		return 0, apperr.Validation(MessageTimeFormat)
	}
	hours, _ := strconv.Atoi(match[1])
	minutes, _ := strconv.Atoi(match[2])
	if hours > 23 || minutes > 59 {
		return 0, apperr.Validation(MessageTimeValid)
	}
	return hours*60 + minutes, nil
}

func truthy(value *string) bool { return value != nil && *value != "" }

// schedule ports the private schedule(): applies the input over current and recomputes the net
// daily workload. Fields absent from the input keep the current value (null clears entry/exit/start).
func schedule(current domain.User, input ScheduleInput) (domain.User, error) {
	entry, exit := current.StandardEntryTime, current.StandardExitTime
	if input.StandardEntryTime.Set {
		entry = input.StandardEntryTime.Value
	}
	if input.StandardExitTime.Set {
		exit = input.StandardExitTime.Value
	}
	lunchEnabled, lunchDuration, workDays := current.LunchEnabled, current.LunchDurationMinutes, current.WorkDays
	if input.LunchEnabled.Set {
		lunchEnabled = input.LunchEnabled.Value
	}
	if input.LunchDurationMinutes.Set {
		lunchDuration = input.LunchDurationMinutes.Value
	}
	if input.WorkDays.Set && input.WorkDays.Value != nil {
		workDays = input.WorkDays.Value
	}
	if workDays == nil {
		workDays = []domain.WorkDay{}
	}
	if lunchDuration < 0 || lunchDuration > maxLunchMinutes {
		return domain.User{}, apperr.Validation(MessageLunchDuration)
	}
	for _, day := range workDays {
		if !domain.IsWorkDay(string(day)) {
			return domain.User{}, apperr.Validation(MessageInvalidWorkDay)
		}
	}

	workload := 0
	if truthy(entry) || truthy(exit) || len(workDays) > 0 {
		if !truthy(entry) || !truthy(exit) || len(workDays) == 0 {
			return domain.User{}, apperr.Validation(MessageScheduleRequired)
		}
		// TS evaluates timeMinutes(exit) first, so an invalid exit is reported before the entry.
		exitMinutes, err := timeMinutes(*exit)
		if err != nil {
			return domain.User{}, err
		}
		entryMinutes, err := timeMinutes(*entry)
		if err != nil {
			return domain.User{}, err
		}
		duration := exitMinutes - entryMinutes
		workload = duration
		if lunchEnabled {
			workload -= lunchDuration
		}
		if duration <= 0 {
			return domain.User{}, apperr.Validation(MessageExitAfterEntry)
		}
		if workload < 1 || workload > maxWorkloadMinutes {
			return domain.User{}, apperr.Validation(MessageWorkloadRange)
		}
	}
	updated := current
	updated.StandardEntryTime, updated.StandardExitTime = entry, exit
	updated.LunchEnabled, updated.LunchDurationMinutes = lunchEnabled, lunchDuration
	updated.WorkDays, updated.DailyWorkloadMinutes = workDays, workload
	if input.WorkStartDate.Set {
		updated.WorkStartDate = input.WorkStartDate.Value
	}
	return updated, nil
}

// UpdateOwnSchedule ports updateOwnSchedule (PUT /api/users/me/daily-workload).
func (s *Service) UpdateOwnSchedule(ctx context.Context, user domain.User, input ScheduleInput) (ScheduleResponse, error) {
	updated, err := schedule(user, input)
	if err != nil {
		return ScheduleResponse{}, err
	}
	saved, err := s.users.SaveUser(ctx, updated)
	if err != nil {
		return ScheduleResponse{}, err
	}
	return ToScheduleResponse(saved), nil
}

// CanAccess ports canAccess: self always; ADMIN only inside its creation subtree; MANAGER only its
// direct reports.
func (s *Service) CanAccess(ctx context.Context, actor, target domain.User) (bool, error) {
	if actor.ID == target.ID {
		return true, nil
	}
	if actor.Role == domain.RoleAdmin {
		return s.users.IsInCreatedSubtree(ctx, actor.ID, target.ID)
	}
	return actor.Role == domain.RoleManager && target.ManagerID != nil && *target.ManagerID == actor.ID, nil
}

// RequireAccess ports requireAccess: 404 when the user does not exist, 403 when it is out of reach.
func (s *Service) RequireAccess(ctx context.Context, actor domain.User, targetID string) (domain.User, error) {
	target, err := s.ByID(ctx, targetID)
	if err != nil {
		return domain.User{}, err
	}
	allowed, err := s.CanAccess(ctx, actor, target)
	if err != nil {
		return domain.User{}, err
	}
	if !allowed {
		return domain.User{}, apperr.ForbiddenWithMessage(MessageNoAccess)
	}
	return target, nil
}

func requireManager(actor domain.User) error {
	if actor.Role != domain.RoleAdmin && actor.Role != domain.RoleManager {
		return apperr.ForbiddenWithMessage(MessageCannotManageUsers)
	}
	return nil
}

func roleOf(value string, fallback domain.UserRole) (domain.UserRole, error) {
	if value == "" {
		return fallback, nil
	}
	role := strings.ToUpper(value)
	if !domain.IsUserRole(role) {
		return "", apperr.Validation(MessageInvalidRole)
	}
	return domain.UserRole(role), nil
}

func isManagingRole(role domain.UserRole) bool {
	return role == domain.RoleAdmin || role == domain.RoleManager
}

// requireAssignableManager checks that managerID is reachable by actor and can manage people.
func (s *Service) requireAssignableManager(ctx context.Context, actor domain.User, managerID string) error {
	manager, err := s.RequireAccess(ctx, actor, managerID)
	if err != nil {
		return err
	}
	if !isManagingRole(manager.Role) {
		return apperr.Validation(MessageInvalidManagerRole)
	}
	if manager.DeactivatedAt != nil {
		return apperr.Validation(MessageManagerDeactivated)
	}
	return nil
}

// List ports list (GET /api/users).
func (s *Service) List(ctx context.Context, actor domain.User) ([]UserResponse, error) {
	if err := requireManager(actor); err != nil {
		return nil, err
	}
	var found []domain.User
	var err error
	if actor.Role == domain.RoleAdmin {
		found, err = s.users.ListCreatedSubtree(ctx, actor.ID)
	} else {
		found, err = s.users.ListManagerTeam(ctx, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	responses := make([]UserResponse, 0, len(found))
	for _, user := range found {
		responses = append(responses, ToResponse(user))
	}
	return responses, nil
}

// Create ports create (POST /api/users).
func (s *Service) Create(ctx context.Context, actor domain.User, input ManagedUserInput) (UserResponse, error) {
	if err := requireManager(actor); err != nil {
		return UserResponse{}, err
	}
	if input.Email.Value == "" || input.Password == "" || input.Role == "" {
		return UserResponse{}, apperr.Validation(MessageCreateRequiredFields)
	}
	email := NormalizeEmail(input.Email.Value)
	exists, err := s.users.EmailExists(ctx, email)
	if err != nil {
		return UserResponse{}, err
	}
	if exists {
		return UserResponse{}, apperr.Conflict(MessageEmailRegistered)
	}
	role, err := roleOf(input.Role, domain.RoleUser)
	if err != nil {
		return UserResponse{}, err
	}
	if actor.Role == domain.RoleManager && role != domain.RoleUser {
		return UserResponse{}, apperr.ForbiddenWithMessage(MessageManagersCreateUsers)
	}
	var managerID *string
	if actor.Role == domain.RoleManager {
		managerID = &actor.ID
	} else if role != domain.RoleAdmin {
		managerID = &actor.ID
		if input.ManagerID.Set && input.ManagerID.Value != nil {
			managerID = input.ManagerID.Value
		}
	}
	if truthy(managerID) {
		if err := s.requireAssignableManager(ctx, actor, *managerID); err != nil {
			return UserResponse{}, err
		}
	}
	blank, err := schedule(domain.User{Email: email, Role: role, ManagerID: managerID, CreatedByID: &actor.ID, WorkDays: []domain.WorkDay{}}, input.ScheduleInput)
	if err != nil {
		return UserResponse{}, err
	}
	passwordHash, err := HashPassword(input.Password, s.bcryptRounds)
	if err != nil {
		return UserResponse{}, err
	}
	user, err := s.users.CreateUser(ctx, NewUser{
		Name: TrimSpace(input.Name), Email: email, PasswordHash: passwordHash, Role: role,
		ManagerID: managerID, CreatedByID: &actor.ID, WorkStartDate: blank.WorkStartDate,
		DailyWorkloadMinutes: blank.DailyWorkloadMinutes, StandardEntryTime: blank.StandardEntryTime,
		StandardExitTime: blank.StandardExitTime, LunchEnabled: blank.LunchEnabled,
		LunchDurationMinutes: blank.LunchDurationMinutes, WorkDays: blank.WorkDays,
	})
	if err != nil {
		return UserResponse{}, err
	}
	return ToResponse(user), nil
}

// Update ports update (PUT /api/users/:userId).
func (s *Service) Update(ctx context.Context, actor domain.User, targetID string, input ManagedUserInput) (UserResponse, error) {
	if err := requireManager(actor); err != nil {
		return UserResponse{}, err
	}
	target, err := s.RequireAccess(ctx, actor, targetID)
	if err != nil {
		return UserResponse{}, err
	}
	email := target.Email
	if input.Email.Set {
		if actor.Role != domain.RoleAdmin {
			return UserResponse{}, apperr.ForbiddenWithMessage(MessageOnlyAdminsChangeEmail)
		}
		email = NormalizeEmail(input.Email.Value)
		if email != target.Email {
			exists, err := s.users.EmailExists(ctx, email)
			if err != nil {
				return UserResponse{}, err
			}
			if exists {
				return UserResponse{}, apperr.Conflict(MessageEmailRegistered)
			}
		}
	}
	role, err := roleOf(input.Role, target.Role)
	if err != nil {
		return UserResponse{}, err
	}
	if role != target.Role && actor.Role != domain.RoleAdmin {
		return UserResponse{}, apperr.ForbiddenWithMessage(MessageOnlyAdminsChangeRole)
	}
	managerID := target.ManagerID
	if role == domain.RoleAdmin {
		managerID = nil
	} else if actor.Role == domain.RoleAdmin && input.ManagerID.Set {
		managerID = input.ManagerID.Value
	}
	if managerID != nil && *managerID == target.ID {
		return UserResponse{}, apperr.Validation(MessageOwnManager)
	}
	if truthy(managerID) {
		if err := s.requireAssignableManager(ctx, actor, *managerID); err != nil {
			return UserResponse{}, err
		}
	}
	emailChanged := email != target.Email
	changed := target
	changed.Name, changed.Email, changed.Role, changed.ManagerID = TrimSpace(input.Name), email, role, managerID
	changed, err = schedule(changed, input.ScheduleInput)
	if err != nil {
		return UserResponse{}, err
	}
	saved, err := s.users.SaveUser(ctx, changed)
	if err != nil {
		return UserResponse{}, err
	}
	if emailChanged {
		if err := s.sessions.RevokeAllBiometricCredentials(ctx, changed.ID); err != nil {
			return UserResponse{}, err
		}
	}
	return ToResponse(saved), nil
}

// AssignManager ports assignManager (PUT /api/users/:userId/manager). managerID nil removes it.
func (s *Service) AssignManager(ctx context.Context, actor domain.User, targetID string, managerID *string) (UserResponse, error) {
	if actor.Role != domain.RoleAdmin {
		return UserResponse{}, apperr.ForbiddenWithMessage(MessageOnlyAdminsAssign)
	}
	target, err := s.RequireAccess(ctx, actor, targetID)
	if err != nil {
		return UserResponse{}, err
	}
	if target.Role == domain.RoleAdmin {
		return UserResponse{}, apperr.Validation(MessageAdminWithoutManager)
	}
	if managerID != nil && *managerID == target.ID {
		return UserResponse{}, apperr.Validation(MessageOwnManager)
	}
	if truthy(managerID) {
		if err := s.requireAssignableManager(ctx, actor, *managerID); err != nil {
			return UserResponse{}, err
		}
	}
	target.ManagerID = managerID
	saved, err := s.users.SaveUser(ctx, target)
	if err != nil {
		return UserResponse{}, err
	}
	return ToResponse(saved), nil
}

// Deactivate ports deactivate: only ADMIN, never self, only inside the creation tree, and only
// after the team has been reassigned. Every session of the target is revoked.
func (s *Service) Deactivate(ctx context.Context, actor domain.User, targetID string) (UserResponse, error) {
	if actor.Role != domain.RoleAdmin {
		return UserResponse{}, apperr.ForbiddenWithMessage(MessageOnlyAdminsDeactivate)
	}
	if actor.ID == targetID {
		return UserResponse{}, apperr.Validation(MessageCannotDeactivateSelf)
	}
	target, err := s.RequireAccess(ctx, actor, targetID)
	if err != nil {
		return UserResponse{}, err
	}
	if target.DeactivatedAt != nil {
		return UserResponse{}, apperr.Conflict(MessageAlreadyDeactivated)
	}
	count, err := s.users.CountActiveDirectReports(ctx, target.ID)
	if err != nil {
		return UserResponse{}, err
	}
	if count > 0 {
		return UserResponse{}, apperr.Conflict(MessageReassignTeam)
	}
	saved, err := s.users.SetDeactivated(ctx, target.ID, true)
	if err != nil {
		return UserResponse{}, err
	}
	if err := s.sessions.RevokeAllRefreshTokens(ctx, target.ID); err != nil {
		return UserResponse{}, err
	}
	if err := s.sessions.RevokeAllBiometricCredentials(ctx, target.ID); err != nil {
		return UserResponse{}, err
	}
	if err := s.sessions.RevokeAllPasswordResetTokens(ctx, target.ID); err != nil {
		return UserResponse{}, err
	}
	return ToResponse(saved), nil
}

// Reactivate ports reactivate. Sessions are not re-issued.
func (s *Service) Reactivate(ctx context.Context, actor domain.User, targetID string) (UserResponse, error) {
	if actor.Role != domain.RoleAdmin {
		return UserResponse{}, apperr.ForbiddenWithMessage(MessageOnlyAdminsReactivate)
	}
	target, err := s.RequireAccess(ctx, actor, targetID)
	if err != nil {
		return UserResponse{}, err
	}
	if target.DeactivatedAt == nil {
		return UserResponse{}, apperr.Conflict(MessageAlreadyActive)
	}
	saved, err := s.users.SetDeactivated(ctx, target.ID, false)
	if err != nil {
		return UserResponse{}, err
	}
	return ToResponse(saved), nil
}
