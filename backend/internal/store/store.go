package store

import (
	"context"
	"errors"

	"github.com/ibs-next/backend/internal/models"
)

var (
	ErrNotFound = errors.New("record not found")
	ErrConflict = errors.New("record already exists")
)

// Repository defines all persistence operations for IBS-Next (implemented by PostgresStore & MemoryStore).
type Repository interface {
	// Admins
	GetAdminByUsername(ctx context.Context, username string) (*models.Admin, error)
	ListAdmins(ctx context.Context) ([]*models.Admin, error)
	CreateAdmin(ctx context.Context, a *models.Admin) error

	// RAS / NAS Devices
	ListRAS(ctx context.Context) ([]*models.RASDevice, error)
	GetRAS(ctx context.Context, id string) (*models.RASDevice, error)
	FindRASByIPOrNASID(ctx context.Context, ip, nasID string) (*models.RASDevice, error)
	CreateRAS(ctx context.Context, r *models.RASDevice) error
	UpdateRAS(ctx context.Context, r *models.RASDevice) error
	DeleteRAS(ctx context.Context, id string) error
	TouchRASLastSeen(ctx context.Context, id string) error

	// Custom VSA Dictionaries
	ListVSAs(ctx context.Context) ([]*models.VSADictionaryEntry, error)
	CreateVSA(ctx context.Context, v *models.VSADictionaryEntry) error
	DeleteVSA(ctx context.Context, id string) error

	// IP Pools
	ListIPPools(ctx context.Context) ([]*models.IPPool, error)
	GetIPPool(ctx context.Context, id string) (*models.IPPool, error)
	CreateIPPool(ctx context.Context, p *models.IPPool) error
	DeleteIPPool(ctx context.Context, id string) error

	// Charge Plans
	ListPlans(ctx context.Context) ([]*models.ChargePlan, error)
	GetPlan(ctx context.Context, id string) (*models.ChargePlan, error)
	CreatePlan(ctx context.Context, p *models.ChargePlan) error
	UpdatePlan(ctx context.Context, p *models.ChargePlan) error
	DeletePlan(ctx context.Context, id string) error

	// User Groups
	ListGroups(ctx context.Context) ([]*models.UserGroup, error)
	GetGroup(ctx context.Context, id string) (*models.UserGroup, error)
	CreateGroup(ctx context.Context, g *models.UserGroup) error
	UpdateGroup(ctx context.Context, g *models.UserGroup) error
	DeleteGroup(ctx context.Context, id string) error

	// Users
	ListUsers(ctx context.Context, search string, status string, groupID string) ([]*models.User, error)
	GetUser(ctx context.Context, id string) (*models.User, error)
	GetUserByUsername(ctx context.Context, username string) (*models.User, error)
	CreateUser(ctx context.Context, u *models.User) error
	UpdateUser(ctx context.Context, u *models.User) error
	DeleteUser(ctx context.Context, id string) error
	AddUserUsage(ctx context.Context, userID string, deltaBytes int64, deltaSeconds int64) (*models.User, error)

	// Active Sessions
	ListActiveSessions(ctx context.Context) ([]*models.ActiveSession, error)
	ListUserActiveSessions(ctx context.Context, username string) ([]*models.ActiveSession, error)
	GetActiveSession(ctx context.Context, uniqueID string) (*models.ActiveSession, error)
	GetActiveSessionByID(ctx context.Context, id string) (*models.ActiveSession, error)
	UpsertActiveSession(ctx context.Context, s *models.ActiveSession) error
	DeleteActiveSession(ctx context.Context, uniqueID string) error
	DeleteActiveSessionsByRAS(ctx context.Context, rasID string) ([]*models.ActiveSession, error)

	// Logs & Metrics
	AppendConnectionLog(ctx context.Context, l *models.ConnectionLog) error
	ListConnectionLogs(ctx context.Context, username string, limit int) ([]*models.ConnectionLog, error)
	AppendAuthLog(ctx context.Context, l *models.AuthLog) error
	ListAuthLogs(ctx context.Context, username string, limit int) ([]*models.AuthLog, error)
	AppendCreditLog(ctx context.Context, l *models.CreditLog) error
	ListCreditLogs(ctx context.Context, username string, limit int) ([]*models.CreditLog, error)
	GetDashboardStats(ctx context.Context) (*models.DashboardStats, error)

	Close()
}
