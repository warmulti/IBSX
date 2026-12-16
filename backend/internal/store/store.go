package store

import (
	"context"
	"errors"
	"time"

	"github.com/ibs-next/backend/internal/models"
)

var (
	ErrNotFound = errors.New("record not found")
	ErrConflict = errors.New("record already exists")
)

// Repository defines all persistence operations for IBS-Next (implemented by PostgresStore & MemoryStore).
type Repository interface {
	// Admins & Resellers
	GetAdmin(ctx context.Context, id string) (*models.Admin, error)
	GetAdminByUsername(ctx context.Context, username string) (*models.Admin, error)
	GetAdminByTelegramID(ctx context.Context, chatID int64) (*models.Admin, error)
	ListAdmins(ctx context.Context) ([]*models.Admin, error)
	CreateAdmin(ctx context.Context, a *models.Admin) error
	UpdateAdmin(ctx context.Context, a *models.Admin) error
	DeleteAdmin(ctx context.Context, id string) error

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

	// Sanaei 3X-UI Panels
	ListXUIPanels(ctx context.Context) ([]*models.XUIPanel, error)
	GetXUIPanel(ctx context.Context, id string) (*models.XUIPanel, error)
	CreateXUIPanel(ctx context.Context, p *models.XUIPanel) error
	UpdateXUIPanel(ctx context.Context, p *models.XUIPanel) error
	DeleteXUIPanel(ctx context.Context, id string) error
	UpdateXUIPanelStatus(ctx context.Context, id string, syncedAt time.Time, status string) error

	// Telegram Bot Settings
	GetBotSettings(ctx context.Context) (*models.BotSettings, error)
	SaveBotSettings(ctx context.Context, s *models.BotSettings) error

	// SibVPN App Settings & Automated Crypto Orders
	GetSibVPNSettings(ctx context.Context) (*models.SibVPNSettings, error)
	SaveSibVPNSettings(ctx context.Context, s *models.SibVPNSettings) error
	CreateSibVPNOrder(ctx context.Context, o *models.SibVPNOrder) error
	GetSibVPNOrder(ctx context.Context, id string) (*models.SibVPNOrder, error)
	UpdateSibVPNOrder(ctx context.Context, o *models.SibVPNOrder) error
	ListSibVPNOrders(ctx context.Context, limit int) ([]*models.SibVPNOrder, error)

	// SibVPN OpenVPN (.ovpn) Server Profiles
	ListSibVPNOvpnProfiles(ctx context.Context) ([]*models.SibVPNOvpnProfile, error)
	CreateSibVPNOvpnProfile(ctx context.Context, p *models.SibVPNOvpnProfile) error
	SetSibVPNOvpnProfileActive(ctx context.Context, id string, active bool) error
	DeleteSibVPNOvpnProfile(ctx context.Context, id string) error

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

	// User Groups (IBSng 1/3/6/12m, Unlimited, Monthly/Total Traffic)
	ListGroups(ctx context.Context) ([]*models.UserGroup, error)
	GetGroup(ctx context.Context, id string) (*models.UserGroup, error)
	GetGroupByName(ctx context.Context, name string) (*models.UserGroup, error)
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
	AddUserUsage(ctx context.Context, userID string, deltaBytes int64, deltaSeconds int64, now time.Time) (*models.User, error)
	ResetUserMonthlyUsageIfDue(ctx context.Context, userID string, now time.Time) (*models.User, error)

	// Add User Saves (IBSng Batch Creation History)
	CreateAddUserSave(ctx context.Context, save *models.AddUserSave) error
	ListAddUserSaves(ctx context.Context, limit int) ([]*models.AddUserSave, error)
	GetAddUserSave(ctx context.Context, id string) (*models.AddUserSave, error)

	// Active Sessions
	ListActiveSessions(ctx context.Context) ([]*models.ActiveSession, error)
	ListUserActiveSessions(ctx context.Context, username string) ([]*models.ActiveSession, error)
	GetActiveSession(ctx context.Context, uniqueID string) (*models.ActiveSession, error)
	GetActiveSessionByID(ctx context.Context, id string) (*models.ActiveSession, error)
	UpsertActiveSession(ctx context.Context, s *models.ActiveSession) error
	DeleteActiveSession(ctx context.Context, uniqueID string) error
	DeleteActiveSessionsByRAS(ctx context.Context, rasID string) ([]*models.ActiveSession, error)

	// Logs, Reports & Metrics
	AppendConnectionLog(ctx context.Context, l *models.ConnectionLog) error
	ListConnectionLogs(ctx context.Context, username string, limit int) ([]*models.ConnectionLog, error)
	ListUsageSummaries(ctx context.Context, limit int) ([]*models.UsageSummary, error)
	AppendAuthLog(ctx context.Context, l *models.AuthLog) error
	ListAuthLogs(ctx context.Context, username string, limit int) ([]*models.AuthLog, error)
	AppendCreditLog(ctx context.Context, l *models.CreditLog) error
	ListCreditLogs(ctx context.Context, username string, limit int) ([]*models.CreditLog, error)
	AppendDepositLog(ctx context.Context, l *models.DepositLog) error
	ListDepositLogs(ctx context.Context, adminUsername string, limit int) ([]*models.DepositLog, error)
	AppendAuditLog(ctx context.Context, l *models.AuditLog) error
	ListAuditLogs(ctx context.Context, limit int) ([]*models.AuditLog, error)
	CleanLogsBefore(ctx context.Context, before time.Time) (int64, error)
	GetDashboardStats(ctx context.Context) (*models.DashboardStats, error)

	Close()
}
