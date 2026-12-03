package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/cimb-niaga/cms/backend/internal/approval"
	"github.com/cimb-niaga/cms/backend/internal/audit"
	"github.com/cimb-niaga/cms/backend/internal/auth"
	"github.com/cimb-niaga/cms/backend/internal/db"
	"github.com/cimb-niaga/cms/backend/internal/handler"
	"github.com/cimb-niaga/cms/backend/internal/notification"
	"github.com/cimb-niaga/cms/backend/internal/repository"
	"github.com/cimb-niaga/cms/backend/internal/rolemgmt"
	"github.com/cimb-niaga/cms/backend/internal/service"
	"github.com/cimb-niaga/cms/pkg/config"
	"github.com/cimb-niaga/cms/pkg/health"
	custommw "github.com/cimb-niaga/cms/pkg/middleware"
	"github.com/cimb-niaga/cms/pkg/reports"

	pkgauth "github.com/cimb-niaga/cms/pkg/auth"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Load configuration from environment
	cfg, err := config.Load("8080")
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// Connect to PostgreSQL
	ctx := context.Background()
	dbPool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to create database pool", "error", err)
		os.Exit(1)
	}
	defer dbPool.Close()

	if err := dbPool.Ping(ctx); err != nil {
		slog.Error("failed to ping database", "error", err)
		os.Exit(1)
	}
	slog.Info("connected to PostgreSQL")
	slog.Info("db pool", "pool", "primary", "max_conns", dbPool.Config().MaxConns)

	// Read-replica pool for list/report/viewer reads (CLAUDE.md Sec 6). Writes,
	// read-after-write and authorization checks stay on dbPool. When
	// DATABASE_REPLICA_URL is unset (local/dev) dbReadPool is the primary.
	// A configured-but-unreachable replica is a startup failure, like the primary.
	dbReadPool := dbPool
	if cfg.DatabaseReplicaURL != "" {
		replicaPool, err := pgxpool.New(ctx, cfg.DatabaseReplicaURL)
		if err != nil {
			slog.Error("failed to create read-replica pool", "error", err)
			os.Exit(1)
		}
		defer replicaPool.Close()
		if err := replicaPool.Ping(ctx); err != nil {
			slog.Error("failed to ping read replica", "error", err)
			os.Exit(1)
		}
		dbReadPool = replicaPool
		slog.Info("connected to PostgreSQL read replica")
		slog.Info("db pool", "pool", "replica", "max_conns", dbReadPool.Config().MaxConns)
	} else {
		slog.Warn("DATABASE_REPLICA_URL not set; master-data export reads from the primary")
	}

	// Connect to Redis
	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		slog.Error("failed to parse Redis URL", "error", err)
		os.Exit(1)
	}
	redisClient := redis.NewClient(redisOpts)
	defer func() { _ = redisClient.Close() }()

	if err := redisClient.Ping(ctx).Err(); err != nil {
		slog.Error("failed to ping Redis", "error", err)
		os.Exit(1)
	}
	slog.Info("connected to Redis")

	smtpMailer, notifyInterval := loadNotificationConfig()
	if _, err := loadFinalOrderConfig(); err != nil {
		slog.Error("failed to load final order config", "error", err)
		os.Exit(1)
	}
	r, err := buildRouter(routerDeps{
		Cfg:        cfg,
		DB:         dbPool,
		DBRead:     dbReadPool,
		Redis:      redisClient,
		SMTPMailer: smtpMailer,
	})
	if err != nil {
		slog.Error("failed to build router", "error", err)
		os.Exit(1)
	}

	// Start HTTP server
	addr := ":" + cfg.Port
	srv := &http.Server{
		Addr:         addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		slog.Info("starting HTTP server", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server error", "error", err)
			os.Exit(1)
		}
	}()

	workerCtx, stopWorker := context.WithCancel(ctx)
	var mailer notification.Mailer // stays a nil interface when SMTP is off
	if smtpMailer != nil {
		mailer = smtpMailer
	}
	go notification.NewWorker(dbPool, mailer, notifyInterval).Run(workerCtx)

	<-done
	slog.Info("shutting down server...")
	stopWorker()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("server shutdown error", "error", err)
		os.Exit(1)
	}

	slog.Info("server stopped gracefully")
}

// routerDeps is everything buildRouter needs from main: config, the primary
// and replica pools, Redis and the (nil when SMTP is off) mailer. Kept as a
// struct so route-walking tests can build the same router (spec
// permission-catalog-coverage task 4.1; no behaviour change).
type routerDeps struct {
	Cfg        *config.Config
	DB         *pgxpool.Pool
	DBRead     *pgxpool.Pool
	Redis      *redis.Client
	SMTPMailer *notification.SMTPMailer
}

// buildRouter wires every service and mounts every route. Moved verbatim out
// of main().
func buildRouter(d routerDeps) (chi.Router, error) {
	cfg, dbPool, dbReadPool, redisClient := d.Cfg, d.DB, d.DBRead, d.Redis

	// Set up Chi router
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	// Client IP: X-Forwarded-For only from TRUSTED_PROXIES (QC F13). Empty in
	// prod behind Nginx = every user shares Nginx's IP for the login rate limit.
	slog.Info("trusted proxies configured", "count", len(cfg.TrustedProxies))
	r.Use(custommw.TrustedRealIP(cfg.TrustedProxies))
	r.Use(custommw.RequestLogger(slog.Default())) // BE-04: JSON slog, msg "http_request"
	r.Use(middleware.Recoverer)
	// BE-08: cancel the request context after 30 s (504 if nothing was written)
	// and cap bodies at 1 MiB except the uploads that set their own cap.
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(custommw.BodyLimit(handler.JSONBodyLimit, handler.IsBodyLimitExempt))

	// Health check endpoint
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Readiness (BE-04): pings primary, replica (when separate) and Redis; 503
	// when any fails. Public like /health; error details only in the log.
	readyChecks := map[string]func(context.Context) error{
		"db":    dbPool.Ping,
		"redis": func(ctx context.Context) error { return redisClient.Ping(ctx).Err() },
	}
	if dbReadPool != dbPool {
		readyChecks["db_replica"] = dbReadPool.Ping
	}
	r.Get("/ready", health.Ready(2*time.Second, readyChecks))

	// Initialize auth dependencies
	tokenBlacklist := pkgauth.NewRedisTokenBlacklist(redisClient)
	tokenService := pkgauth.NewTokenService(pkgauth.TokenConfig{
		SecretKey:          cfg.JWTSecret,
		AccessTokenExpiry:  cfg.AccessTokenExpiry,
		SessionMaxLifetime: cfg.SessionMaxLifetime,
	}, tokenBlacklist)

	userRepo := repository.NewAuthRepository(dbPool)

	// auditWriter is shared by every module that writes audit_logs (change-
	// password here, approvals below) — one writer, one DB pool.
	auditWriter := audit.NewWriter(dbPool)

	rateLimiter := custommw.NewRateLimiter(redisClient, custommw.RateLimitConfig{
		MaxPerUsername: cfg.RateLimitUsername,
		MaxPerIP:       cfg.RateLimitIP,
		Window:         cfg.RateLimitWindow,
	})

	// Create auth service with local provider
	localProvider := auth.NewLocalProvider(userRepo)
	authService := auth.NewService(
		[]pkgauth.Provider{localProvider},
		tokenService,
		userRepo,
		rateLimiter,
	)
	changePasswordService := auth.NewChangePasswordService(userRepo, auditWriter)

	// Create and mount auth handler
	roleMgmtRepo := rolemgmt.NewRepository(dbPool, dbReadPool)
	authHandler := handler.NewAuthHandler(authService, tokenService, userRepo, rateLimiter, changePasswordService).
		WithPermissions(roleMgmtRepo). // GET /auth/me/permissions (primary read)
		WithPartyScope(roleMgmtRepo)   // party_scope in GET /auth/me (role-management-revamp 5.3)
	r.Mount("/api/v1/auth", authHandler.Routes())

	// Screen permissions (permission-catalog-coverage): perm(keys...) passes
	// when the role holds any of the catalog keys (replica read). Mounts with a
	// fixed role guard (master data, GR#3 deviations, RBAC config) keep their
	// RequireRoles after it: the catalog can only narrow those, never widen.
	permEval := rolemgmt.NewPermissionEvaluator(roleMgmtRepo)
	perm := func(keys ...string) func(http.Handler) http.Handler {
		return rolemgmt.RequirePermission(permEval, keys...)
	}
	// VendorPortal screen keys (role-management-revamp): VENDOR-* roles need
	// the vendor-* key (replica read, error -> 500); other roles pass untouched.
	vendorPerm := func(key string) func(http.Handler) http.Handler {
		return rolemgmt.RequireVendorPermission(permEval, key)
	}
	authed := custommw.RequireAuth(tokenService)

	// APPACCESS/ADMIN (ADMIN_PARAM removed, vendor-party-scope D8): set a
	// target user's initial password, forcing a change on their next login (Auth-Local-Lifecycle Task 6),
	// plus the full admin user CRUD (Admin User & Vendor Management spec):
	// list/get/create/update (UserAdminService) and disable/enable (the
	// existing DeactivateUserService, previously unwired). ADMIN is the
	// superuser role and must reach every admin area, matching vendors/atms.
	setInitialPasswordService := auth.NewSetInitialPasswordService(userRepo, auditWriter)
	userAdminRepo := repository.NewUserAdminRepository(dbPool)
	// vendor-options lookup reads from the replica (vendor-party-scope Req 2.7).
	userAdminService := auth.NewUserAdminService(userAdminRepo, repository.NewUserAdminRepository(dbReadPool), auditWriter)
	deactivateService := auth.NewDeactivateUserService(userRepo, auditWriter)
	adminUserHandler := handler.NewAdminUserHandler(setInitialPasswordService, userAdminService, deactivateService)
	r.With(
		custommw.RequireAuth(tokenService),
		// vendor-party-scope D8: ADMIN_PARAM removed; re-checked in UserAdminService.
		custommw.RequireRoles("APPACCESS", "ADMIN"),
	).Mount("/api/v1/admin/users", adminUserHandler.Routes())

	// vendor-user-registration: vendor users + vault assignment (reads replica, writes primary).
	vendorUserAdminService := auth.NewVendorUserAdminService(db.New(dbReadPool), dbPool, auditWriter)
	r.With(
		custommw.RequireAuth(tokenService),
		custommw.RequireRoles("APPACCESS", "ADMIN"),
	).Mount("/api/v1/admin/vendor-users", handler.NewVendorUserAdminHandler(vendorUserAdminService).Routes())

	// (vendor and ATM admin CRUD are wired further down, next to the master-data
	// change service they stage through -- plan.md T4.1/T4.2.)

	// APPACCESS/ADMIN-only: Role Management (.kiro/specs/role-management) —
	// data-driven menu/feature permission catalog + mapping. Self-guarded by
	// the static RequireRoles here (not by rolemgmt.RequirePermission itself)
	// to avoid a bootstrap deadlock ("who grants APPACCESS permission to
	// manage permissions") — see design.md "Middleware". Immediate-apply,
	// audit-only (documented deviation from Golden Rule #3, recorded in
	// project-context.md Sec 12).
	// List/catalog/permission reads hit the replica (spec Req 8); writes +
	// read-after-write use the primary.
	roleMgmtService := rolemgmt.NewPermissionService(roleMgmtRepo, dbPool)
	roleMgmtHandler := handler.NewRoleMgmtHandler(roleMgmtService)
	r.With(
		custommw.RequireAuth(tokenService),
		custommw.RequireRoles("APPACCESS", "ADMIN"),
	).Mount("/api/v1/admin/roles", roleMgmtHandler.Routes())

	// Create and mount ATM Portal handler, protected by RequireAuth
	// (read-only monitoring -> replica).
	atmPortalService := service.NewAtmPortalService(db.New(dbReadPool))
	atmPortalHandler := handler.NewAtmPortalHandler(atmPortalService)
	// Tightened from RequireAuth only (DQ3): VENDOR-* roles are now 403.
	r.With(authed, perm("monitoring.atm-portal")).Mount("/api/v1/atm-portal", atmPortalHandler.Routes())

	// Create and mount DMAA Forecast handler (read-only viewer -> replica).
	dmaaForecastService := service.NewDmaaForecastService(db.New(dbReadPool))
	dmaaForecastHandler := handler.NewDmaaForecastHandler(dmaaForecastService)
	r.With(authed, perm("forecasting.dmaa-forecast")).Mount("/api/v1/dmaa-forecast", dmaaForecastHandler.Routes())

	// Create and mount DSR upload handler. ATM-specific env vars are read
	// directly here (not via pkg/config.Config) since that struct is shared
	// with backend-exq and these settings are ATM-only.
	dsrUploadDir := getenvDefault("DSR_UPLOAD_DIR", "FTP_DATA/DSR")
	dsrRetryBaseURL := getenvDefault("DSR_RETRY_SCHEDULER_BASE_URL", "http://localhost:8090")
	dsrProcessAuth := os.Getenv("DSR_RETRY_SCHEDULER_AUTH")
	dsrHTTPClient := &http.Client{Timeout: 30 * time.Second}
	// Primary on purpose: BuildUploadResult/List read rows the Python commit
	// just wrote (read-after-write across services).
	dsrService := service.NewDsrService(db.New(dbPool), redisClient, dsrHTTPClient, dsrUploadDir, dsrRetryBaseURL, dsrProcessAuth)
	dsrHandler := handler.NewDsrUploadHandler(dsrService)
	// vendor-dsr gates VENDOR-* roles only; internal roles keep the handler's own guards.
	r.With(authed, vendorPerm("vendor-dsr")).Mount("/api/v1/dsr", dsrHandler.Routes())

	// Build the master-data maker-checker engine (plan.md Fase 2) ahead of
	// the approval handler below, since the approval handler now routes
	// through it (not the raw orchestrator) so the apply-on-approve hook
	// (T2.4) actually fires on the live approve/reject path.
	//
	// ApplierRegistry: each entity_type registers its applier as its own
	// CRUD support lands (Fase 3/4) -- "vendor" (T2.3) + "vendor_branch"
	// (T3.1) so far.
	masterDataApplierRegistry := service.ApplierRegistry{
		"vendor":               service.VendorApplier{},
		"vendor_branch":        service.VendorBranchApplier{},
		"vendor_vault":         service.VendorVaultApplier{},
		"vendor_pic":           service.VendorPicApplier{},
		"atm":                  service.ATMApplier{},
		"vendor_package":       service.VendorPackageApplier{},
		"vendor_package_price": service.VendorPackagePriceApplier{},
		"atm_assignment":       service.ATMAssignmentApplier{},
		"dsr_location_map":     service.DsrLocationMapApplier{},
		"vendor_pks":           service.VendorPksApplier{},
		"vendor_pks_type":      service.PksTypeApplier{},
		// ScDD 5.1 cash count parameters + mapping PIC.
		"cash_count_category_params":  service.CashCountCategoryParamsApplier{},
		"cash_count_anomaly_category": service.CashCountAnomalyCategoryApplier{},
		"cash_count_checklist_item":   service.CashCountChecklistItemApplier{},
		"cash_count_area":             service.CashCountAreaApplier{},
		"cash_count_pic":              service.CashCountPicApplier{},
	}
	masterDataChangeRepo := repository.NewMasterDataChangeRepository(dbPool)

	// Create and mount the approval handler. Mounted behind RequireAuth only
	// (no RequireRoles): submit must be reachable by any authenticated maker
	// regardless of role, since role != approval hierarchy (RBAC-Setup). The
	// real per-request authorization (maker != checker, actor == effective
	// approver) is enforced inside the orchestrator itself, not at the route.
	// (auditWriter created earlier, shared with the change-password service.)
	//
	// masterDataApprovalService wraps approvalOrchestrator: for every
	// document_type except "master_data" it is a pure passthrough
	// (identical behavior to the raw orchestrator); for "master_data" it
	// also runs the apply-on-approve hook once the final approval step
	// passes. Wiring it here (not the raw orchestrator) is what makes T3.1+
	// admin endpoints' approvals actually take effect via this shared
	// endpoint.
	approvalRepo := approval.NewRepository(dbPool)
	approvalOrchestrator := approval.NewOrchestrator(approvalRepo, approvalRepo, approvalRepo, auditWriter, nil)
	// Notifications (.claude/sdlc/notification): Send runs inside the business
	// tx; the worker below sends the email outbox and purges after 90 days.
	// Built here (moved up) because the import notifier needs it.
	notificationService := notification.NewService(d.SMTPMailer != nil)
	importBatchRepo := repository.NewMasterDataImportBatchRepository(dbPool, dbPool)
	importNotifier := service.NewImportNotifier(notificationService, dbPool)
	masterDataApprovalService := service.NewMasterDataApprovalService(approvalOrchestrator, masterDataChangeRepo, dbPool, masterDataApplierRegistry, auditWriter).WithImportNotifier(importNotifier)
	approvalHandler := handler.NewApprovalHandler(masterDataApprovalService, approvalRepo).WithMasterDataDetail(masterDataChangeRepo).WithMasterDataBatches(importBatchRepo).WithApplyRetry(masterDataApprovalService)
	r.With(custommw.RequireAuth(tokenService)).Mount("/api/v1/approvals", approvalHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: read access to the master-data maker-checker
	// change log (plan.md T2.7) -- list (filter entity_type/status) + get-by-id
	// with payload/before for diff display.
	masterDataChangeService := service.NewMasterDataChangeService(masterDataChangeRepo, approvalOrchestrator, auditWriter)
	adminMasterDataChangeHandler := handler.NewAdminMasterDataChangeHandler(masterDataChangeService)
	// masterDataAdmin(key) is the route guard for every master-data admin
	// mount below (plan.md T3.6): authenticated + the screen key + ADMIN/
	// ADMIN_PARAM. The same role set is re-checked in
	// MasterDataChangeService.Submit for every write, so a mount that forgets
	// this guard still can't stage a change.
	masterDataAdmin := func(key string) chi.Router {
		return r.With(authed, perm(key), custommw.RequireRoles("ADMIN", "ADMIN_PARAM"))
	}
	mdATMs := masterDataAdmin("settings.atms")
	mdVendors := masterDataAdmin("settings.vendors")
	mdIO := masterDataAdmin("settings.master-data-io")

	// vendorRead (vendor-pks-list Req 9.2): screen key only. Only the vendor
	// list/detail is mounted here (Daftar PKS below has its own key); the
	// handler narrows every write (create/update/disable/enable) to
	// ADMIN/ADMIN_PARAM, and the service re-checks reports.PksViewerRoles.
	// Every vendor sub-resource stays in masterDataAdmin below.
	vendorRead := r.With(authed, perm("settings.vendors", "settings.pks"))

	// Vendor CRUD (Admin User & Vendor Management spec, retrofitted onto
	// maker-checker by plan.md T4.1): reads are direct, but
	// create/update/disable/enable stage a change via masterDataChangeService and
	// return 202; VendorApplier applies it once approved. Mounted before the
	// /vendors/{vendorID}/... sub-resources below, as before.
	vendorAdminRepo := repository.NewVendorAdminRepository(dbPool, dbReadPool)
	vendorAdminService := service.NewVendorAdminService(vendorAdminRepo, masterDataChangeService)
	adminVendorHandler := handler.NewAdminVendorHandler(vendorAdminService)
	vendorRead.Mount("/api/v1/admin/vendors", adminVendorHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: ATM master-data CRUD (Admin ATM Management spec,
	// retrofitted onto maker-checker by plan.md T4.2): reads are direct, but
	// create/update/disable/enable stage a change via masterDataChangeService and
	// return 202; ATMApplier applies it once approved. The existing
	// /api/v1/atm-portal mount stays untouched (read-only monitoring). Mounted
	// before /atms/{atmID}/assignments below, as before.
	atmAdminRepo := repository.NewATMAdminRepository(dbPool, dbReadPool)
	atmAdminService := service.NewATMAdminService(atmAdminRepo, masterDataChangeService)
	adminATMHandler := handler.NewAdminATMHandler(atmAdminService)
	mdATMs.Mount("/api/v1/admin/atms", adminATMHandler.Routes())

	mdIO.Mount("/api/v1/admin/master-data/changes", adminMasterDataChangeHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: region master-data CRUD (.kiro/specs/region-management).
	// Unlike the maker-checker flows above, region mutations apply
	// immediately with an audit-in-tx guarantee (design.md "Documented
	// Deviation", same pattern as rolemgmt.PermissionService) -- no
	// masterDataChangeService involved. List/Count read the replica
	// (dbReadPool); writes + read-after-write use the primary (dbPool).
	regionAdminRepo := repository.NewRegionAdminRepository(dbPool, dbReadPool)
	regionAdminService := service.NewRegionAdminService(regionAdminRepo, dbPool)
	adminRegionHandler := handler.NewAdminRegionHandler(regionAdminService)
	masterDataAdmin("settings.regions").Mount("/api/v1/admin/regions", adminRegionHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: vendor vault CRUD (plan.md T3.2), same
	// maker-checker-native flow as branches below. Built before the branch
	// service so its repo can back the branch-disable "no active children"
	// guard (branchChildCounter below).
	vendorVaultAdminRepo := repository.NewVendorVaultAdminRepository(dbPool, dbReadPool)
	vendorVaultAdminService := service.NewVendorVaultAdminService(vendorVaultAdminRepo, masterDataChangeService)
	adminVendorVaultHandler := handler.NewAdminVendorVaultHandler(vendorVaultAdminService)
	mdVendors.Mount("/api/v1/admin/vendors/{vendorID}/vaults", adminVendorVaultHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: Mapping DSR lokasi -> vault (cit-acm-plan FR2),
	// maker-checker-native; lists read from the replica.
	dsrLocationMapAdminService := service.NewDsrLocationMapAdminService(repository.NewDsrLocationMapAdminRepository(dbPool, dbReadPool), masterDataChangeService)
	mdVendors.Mount("/api/v1/admin/vendors/{vendorID}/dsr-location-maps", handler.NewAdminDsrLocationMapHandler(dsrLocationMapAdminService).Routes())

	// ADMIN/ADMIN_PARAM-only: vendor PIC CRUD (plan.md T3.3), same
	// maker-checker-native flow; list also returns non-blocking warnings.
	vendorPicAdminRepo := repository.NewVendorPicAdminRepository(dbPool, dbReadPool)
	vendorPicAdminService := service.NewVendorPicAdminService(vendorPicAdminRepo, masterDataChangeService)
	adminVendorPicHandler := handler.NewAdminVendorPicHandler(vendorPicAdminService, service.NewVendorPicRoleService(dbPool))
	mdVendors.Mount("/api/v1/admin/vendors/{vendorID}/pics", adminVendorPicHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: PKS vendor writes (spec vendor-pks 8.1), maker-checker.
	// pool = primary for the reminder tx (vendor-pks-list 4.2).
	vendorPksAdminService := service.NewVendorPksAdminService(repository.NewVendorPksAdminRepository(dbPool), masterDataChangeService, dbPool)
	mdVendors.Mount("/api/v1/admin/vendors/{vendorID}/pks", handler.NewAdminVendorPksHandler(vendorPksAdminService).Routes())

	pksTypeRepo := repository.NewPksTypeRepository(dbPool, dbReadPool)
	// Daftar PKS (vendor-pks-list): list on the replica for PksViewerRoles; reminder PUT
	// ADMIN/ADMIN_PARAM only (route + service), immediate + audit in tx (GR#3 deviation D9).
	pksListService := service.NewPksListService(repository.NewPksListRepository(dbReadPool), pksTypeRepo, vendorAdminRepo)
	r.With(authed, perm("settings.pks")).Mount("/api/v1/admin/pks", handler.NewAdminPksHandler(pksListService, vendorPksAdminService).Routes())

	pksTypeAdminService := service.NewPksTypeAdminService(pksTypeRepo, masterDataChangeService)
	masterDataAdmin("settings.pks-types").Mount("/api/v1/admin/pks-types", handler.NewAdminPksTypeHandler(pksTypeAdminService).Routes())

	// ADMIN/ADMIN_PARAM-only: vendor package CRUD (plan.md T3.4), same
	// maker-checker-native flow; price is a decimal string (numeric(20,2)).
	vendorPackageAdminRepo := repository.NewVendorPackageAdminRepository(dbPool, dbReadPool)
	vendorPackageAdminService := service.NewVendorPackageAdminService(vendorPackageAdminRepo, masterDataChangeService)
	adminVendorPackageHandler := handler.NewAdminVendorPackageHandler(vendorPackageAdminService)
	mdVendors.Mount("/api/v1/admin/vendors/{vendorID}/packages", adminVendorPackageHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: vendor package price CRUD (vendor-pricing
	// plan.md P20), same maker-checker-native flow. Prices are decimal
	// strings (numeric(20,2)); there is no Enable since a price row is
	// effective-dated history, not a togglable entity -- Disable ends its
	// validity, a new period is a new row.
	vendorPackagePriceAdminRepo := repository.NewVendorPackagePriceAdminRepository(dbPool, dbReadPool)
	vendorPackagePriceAdminService := service.NewVendorPackagePriceAdminService(vendorPackagePriceAdminRepo, masterDataChangeService)
	adminVendorPackagePriceHandler := handler.NewAdminVendorPackagePriceHandler(vendorPackagePriceAdminService)
	mdVendors.Mount("/api/v1/admin/vendors/{vendorID}/package-prices", adminVendorPackagePriceHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: vendor branch CRUD (plan.md T3.1) -- staged via
	// masterDataChangeService.Submit (maker-checker-native, D1), applied by
	// VendorBranchApplier once approved via /api/v1/approvals above.
	// branchChildCounter backs Disable's "no active vault/PIC/package" guard
	// (perbaikan-rbac plan.md): reuses the vault/pic/package repos built above.
	vendorBranchAdminRepo := repository.NewVendorBranchAdminRepository(dbPool, dbReadPool)
	branchChildCounter := branchChildCounterAdapter{vaults: vendorVaultAdminRepo, pics: vendorPicAdminRepo, packages: vendorPackageAdminRepo}
	vendorBranchAdminService := service.NewVendorBranchAdminService(vendorBranchAdminRepo, masterDataChangeService, branchChildCounter)
	adminVendorBranchHandler := handler.NewAdminVendorBranchHandler(vendorBranchAdminService)
	mdVendors.Mount("/api/v1/admin/vendors/{vendorID}/branches", adminVendorBranchHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: read-only "ATM" sub-tab on the vendor branch
	// detail page (.kiro/specs/vendor-branch-atms). Display-only, no
	// maker-checker -- reads the REPLICA (dbReadPool), never the primary.
	branchATMRepo := repository.NewBranchATMRepository(dbReadPool)
	branchATMService := service.NewBranchATMService(branchATMRepo)
	adminBranchATMHandler := handler.NewAdminBranchATMHandler(branchATMService)
	mdVendors.Mount("/api/v1/admin/vendors/{vendorID}/branches/{branchID}/atms", adminBranchATMHandler.Routes())

	// ADMIN/ADMIN_PARAM-only: ATM assignment (kelolaan) CRUD (plan.md T3.5),
	// same maker-checker-native flow; overlap is a clean 409 at submit time and
	// again at apply time (exclusion constraint, see ATMAssignmentApplier).
	// Mounted beside /api/v1/admin/atms above -- chi picks the more specific
	// {atmID}/assignments pattern (route-mount cleanup is T3.6).
	atmAssignmentAdminRepo := repository.NewATMAssignmentAdminRepository(dbPool, dbReadPool)
	atmAssignmentAdminService := service.NewATMAssignmentAdminService(atmAssignmentAdminRepo, masterDataChangeService)
	adminATMAssignmentHandler := handler.NewAdminATMAssignmentHandler(atmAssignmentAdminService)
	mdATMs.Mount("/api/v1/admin/atms/{atmID}/assignments", adminATMAssignmentHandler.Routes())
	mdATMs.Get("/api/v1/admin/atms/{atmID}/assignment-package-options", adminATMAssignmentHandler.PackageOptions)

	// CSV import of master data (plan.md T5.3 dry-run, T5.4 confirm). It validates
	// and stages a write flow, so it reads the PRIMARY (dbPool), never the
	// replica. Confirm builds the per-entity admin services over a collector
	// (the same validation/payload/"before" code as the single-record
	// endpoints) and stages the result as ONE batch under one approval.
	cashCountPicImportRepo := repository.NewCashCountPicAdminRepository(dbPool, dbPool) // primary: import validates a write flow
	masterDataImporter := service.NewMasterDataImporter(repository.NewMasterDataExportRepository(dbPool)).WithCashCountPics(cashCountPicImportRepo).WithConfirm(service.ImportConfirmDeps{
		Batches:      importBatchRepo,
		Orchestrator: approvalOrchestrator,
		Audit:        auditWriter,
		Notifier:     importNotifier,
		Services: func(sub service.ImportSubmitter) service.ImportServices {
			return service.ImportServices{
				Vendors:       service.NewVendorAdminService(vendorAdminRepo, sub),
				Branches:      service.NewVendorBranchAdminService(vendorBranchAdminRepo, sub, branchChildCounter),
				Vaults:        service.NewVendorVaultAdminService(vendorVaultAdminRepo, sub),
				PICs:          service.NewVendorPicAdminService(vendorPicAdminRepo, sub),
				ATMs:          service.NewATMAdminService(atmAdminRepo, sub),
				Assignments:   service.NewATMAssignmentAdminService(atmAssignmentAdminRepo, sub),
				CashCountPICs: service.NewCashCountPicAdminService(cashCountPicImportRepo, sub),
			}
		},
	})
	mdIO.Mount("/api/v1/admin/master-data/import", handler.NewAdminMasterDataImportHandler(masterDataImporter).WithRateLimit(redisClient).WithHistory(service.NewMasterDataImportHistoryService(importBatchRepo)).Routes())

	// ScDD 5.1 cash count parameters + mapping PIC. Read: maker role + ADMIN;
	// change: the service re-checks the maker role per entity type (CC-CWM /
	// CC-CCR only — ADMIN is rejected as maker, AC-5.1-14).
	// Screen key first: cash-count.parameters / cash-count.pic-mapping.
	cashCount := func(key string, roles ...string) chi.Router {
		return r.With(authed, perm(key), custommw.RequireRoles(roles...))
	}
	ccParamsCWM := cashCount("cash-count.parameters", "CC-CWM", "ADMIN")
	ccParamsCCR := cashCount("cash-count.parameters", "CC-CCR", "ADMIN")
	ccPicMapCWM := cashCount("cash-count.pic-mapping", "CC-CWM", "ADMIN")
	ccParamsCWM.Mount("/api/v1/cash-count/category-params", handler.NewCashCountCategoryParamsHandler(
		service.NewCashCountCategoryParamsAdminService(repository.NewCashCountCategoryParamsAdminRepository(dbPool, dbReadPool), masterDataChangeService)).Routes())
	ccParamsCCR.Mount("/api/v1/cash-count/anomaly-categories", handler.NewCashCountAnomalyCategoryHandler(
		service.NewCashCountAnomalyCategoryAdminService(repository.NewCashCountAnomalyCategoryAdminRepository(dbPool, dbReadPool), masterDataChangeService)).Routes())
	ccParamsCCR.Mount("/api/v1/cash-count/checklist-items", handler.NewCashCountChecklistItemHandler(
		service.NewCashCountChecklistItemAdminService(repository.NewCashCountChecklistItemAdminRepository(dbPool, dbReadPool), masterDataChangeService)).Routes())
	ccPicMapCWM.Mount("/api/v1/cash-count/areas", handler.NewCashCountAreaHandler(
		service.NewCashCountAreaAdminService(repository.NewCashCountAreaAdminRepository(dbPool, dbReadPool), masterDataChangeService)).Routes())
	ccPicMapCWM.Mount("/api/v1/cash-count/pics", handler.NewCashCountPicHandler(
		service.NewCashCountPicAdminService(repository.NewCashCountPicAdminRepository(dbPool, dbReadPool), masterDataChangeService)).Routes())
	// CSV import of mapping PIC (AC-5.1-11): same importer, reachable by CC-CWM;
	// the service accepts only cash-count-pics from CC-CWM. No history here.
	cashCount("cash-count.pic-mapping", "CC-CWM").Mount("/api/v1/cash-count/import",
		handler.NewAdminMasterDataImportHandler(masterDataImporter).WithRateLimit(redisClient).Routes())

	// Admin-only: hierarchy/delegation/leave management (RBAC-Setup Task 8),
	// plus the RBAC settings menu's read-only list views + policy create/edit
	// (RBAC Settings Menu spec). Widened to include APPACCESS alongside
	// ADMIN/ADMIN_PARAM (Requirement 3).
	//
	// List views read the replica; policy writes stay on the primary.
	adminApprovalHandler := handler.NewAdminApprovalHandler(approvalRepo, auditWriter)
	rbacReadRepo := repository.NewRbacReadRepository(dbReadPool)
	rbacPolicyStore := repository.NewApprovalPolicyStore(dbPool)
	rbacListHandler := handler.NewRbacListHandler(rbacReadRepo, rbacPolicyStore, auditWriter)
	// AdminApprovalHandler.Routes() and RbacListHandler.Routes() cannot both be
	// Mount()-ed at this prefix (chi panics: two mounts can't share one exact
	// path). Register each handler's routes directly on the shared router
	// instead — chi resolves the static "/users/hierarchy" ahead of the
	// "/users/{id}/hierarchy" param route, so both sets coexist correctly.
	// Per-route screen key (settings.rbac-*) in front of the fixed role guard.
	r.With(authed).Route("/api/v1/admin/approval", func(ar chi.Router) {
		rbac := func(key string) chi.Router {
			return ar.With(perm(key), custommw.RequireRoles("ADMIN", "ADMIN_PARAM", "APPACCESS"))
		}
		users, delegations, leaves, policies := rbac("settings.rbac-users"), rbac("settings.rbac-delegations"), rbac("settings.rbac-leaves"), rbac("settings.rbac-policies")

		users.Put("/users/{id}/hierarchy", adminApprovalHandler.SetHierarchy)
		delegations.Post("/delegations", adminApprovalHandler.CreateDelegation)
		delegations.Delete("/delegations/{id}", adminApprovalHandler.RevokeDelegation)
		leaves.Post("/leaves", adminApprovalHandler.CreateLeave)

		users.Get("/users/hierarchy", rbacListHandler.ListUserHierarchy)
		delegations.Get("/delegations", rbacListHandler.ListDelegations)
		leaves.Get("/leaves", rbacListHandler.ListLeaves)
		policies.Get("/policies", rbacListHandler.ListPolicies)
		policies.Post("/policies", rbacListHandler.CreatePolicy)
		policies.Put("/policies/{id}", rbacListHandler.UpdatePolicy)
	})

	// Create and mount the Vendor Request handler (DMAA forecast -> CIT
	// vendor replenishment order, self-contained maker-checker state
	// machine — request-replenish-to-vendor spec). Mounted behind
	// RequireAuth only, matching the approval handler above: the per-
	// endpoint role subset (maker/checker/viewer) is applied inside
	// Routes() itself since it differs per route, and actor-level
	// authorization (creator/checker/four-eyes) is enforced in the service.
	vendorRequestService := service.NewVendorRequestService(dbPool).WithNotifier(notificationService)

	// ADMIN-only: Area ACM (cit-acm-plan FR7) -- immediate-apply + audit in tx,
	// same documented GR#3 deviation as regions; role re-checked in the service.
	// Built after notificationService: assigning branches creates vault plans and notifies (FR7.3).
	adminAcmAreaHandler := handler.NewAdminAcmAreaHandler(service.NewAcmAreaAdminService(dbPool, dbReadPool).WithNotifier(notificationService))
	r.With(authed, perm("settings.acm-areas"), custommw.RequireRoles("ADMIN")).Mount("/api/v1/admin/acm-areas", adminAcmAreaHandler.Routes())
	// CIT -> Penetapan Vault (cit-acm-plan FR3-FR6): ACM area plans; membership +
	// per-action role re-checked in the service (ADMIN read-only). The same service
	// backs the ATM-SPV vault review routes on Vendor Request.
	vaultPlanService := service.NewVaultPlanService(dbPool, dbReadPool).WithNotifier(notificationService)
	r.With(authed, perm("cit.vault-plan")).Mount("/api/v1/vault-plans", handler.NewVaultPlanHandler(vaultPlanService).Routes())
	// Kirim ke vendor (cit-send-vendor): VendorPortal orders for VENDOR-USER
	// (scope re-read from users in the service); list on the replica.
	vendorOrderService := service.NewVendorOrderService(dbPool, dbReadPool, roleMgmtRepo).WithNotifier(notificationService)
	vendorRequestHandler := handler.NewVendorRequestHandler(vendorRequestService).WithVaultReview(vaultPlanService).
		WithVendorSide(vendorOrderService, vendorRequestService).WithPermissions(permEval)
	r.With(custommw.RequireAuth(tokenService)).Mount("/api/v1/vendor-requests", vendorRequestHandler.Routes())
	vendorOrderHandler := handler.NewVendorOrderHandler(vendorOrderService, vendorPerm)
	r.With(authed, vendorPerm("vendor-orders")).Mount("/api/v1/vendor/replenish-orders", vendorOrderHandler.Routes())
	// replenishment-realisasi FR4-FR6: classifications written by the Python job; reads on the replica.
	r.With(authed, vendorPerm("vendor-realizations")).Mount("/api/v1/vendor/replenish-realizations", vendorOrderHandler.RealizationRoutes())
	r.With(custommw.RequireAuth(tokenService)).Mount("/api/v1/replenishment",
		handler.NewReplenishmentHandler(service.NewReplenishmentReadService(dbReadPool)).WithPermissions(permEval).Routes())
	// dsr-late-report FR4: monthly late/missing DSR per vendor branch, read on the replica; DSR_LATE_START_DATE
	// (same value as the Python RETRY_DSR_LATE_START_DATE) empty = report off.
	dsrLateStart, err := reports.ParseDsrLateStartDate(getenvDefault("DSR_LATE_START_DATE", ""))
	if err != nil {
		return nil, fmt.Errorf("invalid DSR_LATE_START_DATE: %w", err)
	}
	r.With(custommw.RequireAuth(tokenService)).Mount("/api/v1/dsr-late-reports",
		handler.NewDsrLateHandler(service.NewDsrLateReportService(dbReadPool, dsrLateStart)).WithPermissions(permEval).Routes())
	// Hari libur (FR1): ADMIN only (route + service), immediate apply + audit in the same tx (GR#3 deviation).
	r.With(custommw.RequireAuth(tokenService)).Mount("/api/v1/admin/holidays",
		handler.NewAdminHolidayHandler(service.NewHolidayAdminService(dbPool, dbReadPool)).WithPermissions(permEval).Routes())

	// Kuota kunjungan replenish per ATM (.claude/sdlc/atm-visit-quota): read
	// for viewers, reset/cancel-visit for checkers (re-checked in service).
	// Primary pool (plan D1: read right after approve/reset/cancel).
	atmVisitQuotaHandler := handler.NewAtmVisitQuotaHandler(service.NewAtmVisitQuotaService(dbPool)).WithPermissions(permEval)
	r.With(custommw.RequireAuth(tokenService)).Mount("/api/v1/atm-visit-quotas", atmVisitQuotaHandler.Routes())

	// Every authenticated role (VENDOR-USER too) reads only its own
	// notifications; list/unread-count on the replica, mark-read on primary.
	notificationHandler := handler.NewNotificationHandler(notification.NewRepository(dbPool, dbReadPool))
	r.With(custommw.RequireAuth(tokenService)).Mount("/api/v1/notifications", notificationHandler.Routes())

	// Create and mount the Audit Log Viewer handler (read-only, admin-only).
	auditLogRepo := repository.NewAuditLogRepository(dbReadPool)
	auditLogService := service.NewAuditLogReadService(auditLogRepo)
	auditLogHandler := handler.NewAuditLogHandler(auditLogService)
	r.With(authed, perm("monitoring.audit-logs")).Mount("/api/v1/audit-logs", auditLogHandler.Routes())

	return r, nil
}

// branchChildCounterAdapter composes the vault/pic/package admin repos into
// the single service.VendorBranchChildCounter surface VendorBranchAdminService
// needs for its disable guard (perbaikan-rbac plan.md) -- each repo already
// exposes a CountActiveByBranch method, this just gives each one a distinct
// name on the shared interface.
type branchChildCounterAdapter struct {
	vaults   *repository.VendorVaultAdminRepository
	pics     *repository.VendorPicAdminRepository
	packages *repository.VendorPackageAdminRepository
}

func (a branchChildCounterAdapter) CountActiveVaultsByBranch(ctx context.Context, branchID int64) (int64, error) {
	return a.vaults.CountActiveByBranch(ctx, branchID)
}

func (a branchChildCounterAdapter) CountActivePicsByBranch(ctx context.Context, branchID int64) (int64, error) {
	return a.pics.CountActiveByBranch(ctx, branchID)
}

func (a branchChildCounterAdapter) CountActivePackagesByBranch(ctx context.Context, branchID int64) (int64, error) {
	return a.packages.CountActiveByBranch(ctx, branchID)
}

// getenvDefault reads an environment variable, returning def when unset/empty.
func getenvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadNotificationConfig reads the ATM-only SMTP settings (like DSR_*, not in
// the shared pkg/config). SMTP_HOST empty = email disabled (outbox rows are
// written as "skipped"); SMTP_HOST set without SMTP_FROM is a startup error.
func loadNotificationConfig() (*notification.SMTPMailer, time.Duration) {
	interval, err := time.ParseDuration(getenvDefault("NOTIFICATION_EMAIL_POLL_INTERVAL", "60s"))
	if err != nil || interval <= 0 {
		slog.Error("invalid NOTIFICATION_EMAIL_POLL_INTERVAL", "error", err)
		os.Exit(1)
	}
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		slog.Warn("SMTP_HOST not set: notification emails are disabled (stored as skipped)")
		return nil, interval
	}
	from := os.Getenv("SMTP_FROM")
	if from == "" {
		slog.Error("SMTP_FROM is required when SMTP_HOST is set")
		os.Exit(1)
	}
	return &notification.SMTPMailer{
		Host:     host,
		Port:     getenvDefault("SMTP_PORT", "587"),
		User:     os.Getenv("SMTP_USER"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     from,
	}, interval
}
