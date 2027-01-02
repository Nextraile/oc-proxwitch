package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"rotator/backend/internal/api"
	"rotator/backend/internal/api/handler"
	"rotator/backend/internal/api/sse"
	"rotator/backend/internal/config"
	"rotator/backend/internal/domain"
	"rotator/backend/internal/egress"
	"rotator/backend/internal/egress/manual"
	"rotator/backend/internal/egress/warp"
	"rotator/backend/internal/gateway"
	"rotator/backend/internal/observability"
	"rotator/backend/internal/observability/metrics"
	"rotator/backend/internal/pool"
	"rotator/backend/internal/rotation"
	"rotator/backend/internal/storage/sqlite"
)

const migrationsDir = "migrations"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runDiscovery(ctx context.Context, run func(context.Context)) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(ctx)
	}()
	return done
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logLevel := configSlogLevel(cfg.LogLevel)
	backendLogDir := filepath.Join(cfg.LogDir, "backend")
	apiLogger, closeAPI, err := observability.NewFileLogger(filepath.Join(backendLogDir, "api.log"), logLevel)
	if err != nil {
		return fmt.Errorf("api logger: %w", err)
	}
	defer func() {
		if err := closeAPI(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	gatewayLogger, closeGateway, err := observability.NewFileLogger(filepath.Join(backendLogDir, "gateway.log"), logLevel)
	if err != nil {
		return fmt.Errorf("gateway logger: %w", err)
	}
	defer func() {
		if err := closeGateway(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	rotationLogger, closeRotation, err := observability.NewFileLogger(filepath.Join(backendLogDir, "rotation.log"), logLevel)
	if err != nil {
		return fmt.Errorf("rotation logger: %w", err)
	}
	defer func() {
		if err := closeRotation(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	logger := apiLogger

	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(signalCtx)
	defer cancel()

	db, err := sqlite.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := sqlite.Migrate(ctx, db, migrationsDir); err != nil {
		return err
	}

	eventBus := observability.NewEventBus()
	stopEventLogger := observability.StartEventLogger(ctx, eventBus, rotationLogger)
	defer stopEventLogger()
	registry, err := pool.NewRegistry(db, pool.Options{
		TTLs: map[domain.BurnReason]time.Duration{
			domain.BurnReasonQuotaExceeded:    cfg.TTLQuotaExceeded,
			domain.BurnReasonConnectionFailed: cfg.TTLConnectionFailed,
			domain.BurnReasonTLSFailed:        cfg.TTLTLSFailed,
			domain.BurnReasonTimeout:          cfg.TTLTimeout,
			domain.BurnReasonManual:           cfg.TTLManual,
		},
		PurgeInterval: cfg.BurnPurgeInterval,
		OnBurned: func(entry domain.BurnedIP) {
			eventBus.Publish(observability.NewIPBurnedEvent(entry))
		},
		OnPurged: func(ip *domain.IP, reason *domain.BurnReason, source string) {
			eventBus.Publish(observability.NewIPPurgedEvent(ip, reason, source))
		},
	})
	if err != nil {
		return err
	}
	registry.Start(ctx)
	defer registry.Stop()

	provider, err := newEgressProvider(cfg, rotationLogger)
	if err != nil {
		return err
	}
	searcher, err := rotation.NewSearcher(rotation.SearchOptions{
		Egress:      provider,
		Pool:        pool.NewSelector(registry),
		MaxAttempts: cfg.RotationMaxAttempts,
		MinInterval: cfg.RotationMinInterval,
	})
	if err != nil {
		return err
	}
	rotationRepo, err := rotation.NewRepo(db)
	if err != nil {
		return err
	}
	var gatewayHandler *gateway.Gateway
	var recycler *rotation.Recycler
	engineOptions := rotation.EngineOptions{
		Events:          eventBus,
		Burner:          registry,
		RotationWaitMax: cfg.RotationWaitMax,
		FailureCooldown: cfg.FailureCooldown,
	}
	if cfg.AutoRecycleEnabled {
		engineOptions.OnRotationSucceeded = func() {
			if recycler != nil {
				recycler.RecordSuccess()
			}
		}
	}
	engine, err := rotation.NewEngine(rotationRepo, searcher, engineOptions)
	if err != nil {
		return err
	}
	if cfg.AutoRecycleEnabled {
		recycler, err = rotation.NewRecycler(rotation.RecyclerOptions{
			Threshold: cfg.AutoRecycleThreshold,
			FlagPath:  filepath.Join(filepath.Dir(cfg.DBPath), ".recycle_requested"),
			Command:   cfg.AutoRecycleCommand,
			Idle: func() bool {
				if gatewayHandler == nil {
					return false
				}
				return engine.ActiveStreams() == 0 &&
					gatewayHandler.InFlight() == 0 &&
					engine.CurrentRotationID() == ""
			},
			Shutdown: cancel,
		})
		if err != nil {
			return err
		}
	}
	if _, err := engine.Trigger(ctx, domain.TriggerReactive); err != nil {
		logger.Warn("startup rotation trigger failed", "error", err)
	}

	statusBuilder := observability.NewStatusBuilder(observability.StatusBuilderOptions{
		EgressSource: string(cfg.EgressSource),
		StartedAt:    time.Now(),
		State: func() observability.StatusState {
			rotationID := engine.CurrentRotationID()
			state := observability.StatusState{Searching: rotationID != ""}
			if rotationID != "" {
				state.CurrentRotationID = &rotationID
			}
			if activeIP := engine.ActiveIP(); activeIP != nil {
				value := string(*activeIP)
				state.ActiveIP = &value
			}
			return state
		},
	})

	collector := metrics.New()
	usageStore := gateway.NewSQLUsageStore(db)
	var modelCatalog gateway.ModelCatalogStore
	var discoveryWorker *gateway.ModelDiscovery
	if cfg.ModelDiscoveryEnabled {
		modelCatalog = gateway.NewSQLModelCatalogStore(db)
		discoveryWorker, err = gateway.NewModelDiscovery(gateway.ModelDiscoveryOptions{
			URL:          cfg.ModelDiscoveryURL,
			Interval:     cfg.ModelDiscoveryInterval,
			EgressMode:   string(cfg.EgressMode),
			LeaseTimeout: cfg.RotationWaitMax,
			Store:        modelCatalog,
			Engine:       engine,
			Logger:       gatewayLogger,
		})
		if err != nil {
			return err
		}
	}
	gatewayHandler, err = gateway.New(engine, gateway.Options{
		Upstream: gateway.UpstreamOptions{
			BaseURL:       cfg.OpenCodeUpstreamURL,
			AnthropicURL:  cfg.OpenCodeAnthropicURL,
			ModelsURL:     cfg.OpenCodeModelsURL,
			APIKey:        cfg.OpenCodeAPIKey,
			ClientVersion: cfg.OpenCodeClientVersion,
			DefaultModel:  cfg.OpenCodeDefaultModel,
		},
		EgressMode:            string(cfg.EgressMode),
		EgressSource:          string(cfg.EgressSource),
		ModelDiscoveryEnabled: cfg.ModelDiscoveryEnabled,
		ModelCatalog:          modelCatalog,
		ModelDiscoveryFailed: func() bool {
			return discoveryWorker != nil && discoveryWorker.Failed()
		},
		UsageStore:          usageStore,
		MaxRetries:          cfg.GatewayMaxRetries,
		ProbeThresholdBytes: cfg.GatewayProbeThresholdBytes,
		ProbeMaxTokens:      cfg.GatewayProbeMaxTokens,
		DisableProbe:        !cfg.GatewayProbeEnabled,
		MaxRetryBodyBytes:   cfg.GatewayMaxRetryBodyBytes,
		UpstreamTimeout:     cfg.GatewayUpstreamTimeout,
		RotationWaitMax:     cfg.RotationWaitMax,
		TimeoutRetryMax:     cfg.TimeoutRetryMax,
		TimeoutBackoffBase:  cfg.TimeoutBackoffBase,
		TimeoutBackoffMax:   cfg.TimeoutBackoffMax,
		Metrics:             collector,
		Logger:              gatewayLogger,
	})
	if err != nil {
		return err
	}
	if discoveryWorker != nil {
		discoveryDone := runDiscovery(ctx, discoveryWorker.Run)
		defer func() {
			cancel()
			<-discoveryDone
		}()
	}
	if recycler != nil {
		go func() {
			if err := recycler.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				logger.Warn("recycle failed", "error", err)
			}
		}()
	}
	statusHandler := handler.NewStatusHandler(statusBuilder)
	burnedHandler := handler.NewBurnedHandler(registry, collector, handler.BurnedHandlerOptions{Now: time.Now})
	rotationHandler := handler.NewRotationHandler(engine, rotationRepo, registry, collector)
	metricsHandler := handler.NewMetricsHandler(collector)
	providerHealthy := func(ctx context.Context) bool {
		checker, ok := provider.(egress.HealthChecker)
		if !ok {
			return false
		}
		return checker.Health(ctx)
	}
	healthHandler := handler.NewHealthHandler(handler.HealthOptions{
		Lease: func() handler.LeaseSnapshot {
			snapshot := engine.LeaseStatus()
			return handler.LeaseSnapshot{
				IP:            snapshot.IP,
				Source:        snapshot.Source,
				AcquiredAt:    snapshot.AcquiredAt,
				HasLease:      snapshot.HasLease,
				HasDialer:     snapshot.HasDialer,
				TraceChecked:  snapshot.TraceChecked,
				TraceVerified: snapshot.TraceVerified,
			}
		},
		ProviderHealthy: providerHealthy,
		EgressSource:    string(cfg.EgressSource),
		EgressMode:      string(cfg.EgressMode),
		WarpVerifyTrace: cfg.WarpVerifyTrace,
		Now:             time.Now,
	})
	usageHandler := handler.NewUsageHandler(handler.UsageOptions{
		Now: time.Now,
		Today: func(ctx context.Context, since int64) (handler.UsageTotals, error) {
			totals, err := usageStore.Today(ctx, since)
			return handler.UsageTotals{
				PromptTokens:     totals.PromptTokens,
				CompletionTokens: totals.CompletionTokens,
				TotalTokens:      totals.TotalTokens,
				Requests:         totals.Requests,
			}, err
		},
		ByModel: func(ctx context.Context, since int64) ([]handler.UsageModel, error) {
			models, err := usageStore.ByModel(ctx, since)
			if err != nil {
				return nil, err
			}
			rows := make([]handler.UsageModel, 0, len(models))
			for _, model := range models {
				rows = append(rows, handler.UsageModel{
					Model:            model.Model,
					PromptTokens:     model.PromptTokens,
					CompletionTokens: model.CompletionTokens,
					TotalTokens:      model.TotalTokens,
					Requests:         model.Requests,
				})
			}
			return rows, nil
		},
		Recent: func(ctx context.Context, since int64) (handler.UsageRecent, error) {
			recent, err := usageStore.Recent(ctx, since)
			return handler.UsageRecent{
				TotalTokens: recent.TotalTokens,
				Requests:    recent.Requests,
				DurationMS:  recent.DurationMS,
			}, err
		},
	})

	hub, err := sse.NewHub(eventBus, sse.Options{})
	if err != nil {
		return err
	}
	defer hub.Close()
	sseHandler := sse.NewHandler(hub, sse.HandlerOptions{})
	stopHubWatch := make(chan struct{})
	defer close(stopHubWatch)
	go func() {
		select {
		case <-ctx.Done():
			hub.Close()
		case <-stopHubWatch:
		}
	}()

	server, err := api.NewServer(":"+strconv.Itoa(cfg.Port), api.Routes{
		GetStatus:       statusHandler.Get,
		StreamEvents:    sseHandler.ServeHTTP,
		ListBurnedIPs:   burnedHandler.List,
		PurgeBurnedIPs:  burnedHandler.DeleteAll,
		GetBurnedIP:     burnedHandler.Get,
		PurgeBurnedIP:   burnedHandler.Delete,
		ListRotations:   rotationHandler.List,
		CreateRotation:  rotationHandler.Create,
		GetRotation:     rotationHandler.Get,
		GetMetrics:      metricsHandler.Metrics,
		GetHealth:       metricsHandler.Health,
		GetHealthEgress: healthHandler.GetEgress,
		GetHealthReady:  healthHandler.GetReady,
		GetUsage:        usageHandler.Get,
		Gateway:         gatewayHandler.Handler(),
	}, api.Options{
		AllowedOrigins: cfg.CORSAllowedOrigins,
		Logger:         logger,
		GatewayLogger:  gatewayLogger,
	})
	if err != nil {
		return err
	}
	logger.Info("listening", "addr", ":"+strconv.Itoa(cfg.Port))
	return server.Run(ctx)
}

func newEgressProvider(cfg config.Config, logger *slog.Logger) (egress.Provider, error) {
	warnTraceIgnored := func() {
		if cfg.WarpVerifyTrace && logger != nil {
			logger.Warn("WARP_VERIFY_TRACE ignored: trace verification requires control-api wrapper mode",
				"egress_source", string(cfg.EgressSource),
				"warp_rotate_mode", string(cfg.WarpRotateMode))
		}
	}
	switch cfg.EgressSource {
	case config.EgressSourceWarp:
		switch cfg.WarpRotateMode {
		case config.WarpRotateModeStatic:
			warnTraceIgnored()
			return warp.NewStaticProxy(cfg.WarpProxyAddr, nil), nil
		case config.WarpRotateModeControlAPI:
			if strings.TrimSpace(cfg.WarpProxyAddr) != "" {
				opts := warp.ControlOptions{
					ProxyAddr:   cfg.WarpProxyAddr,
					RotateURL:   cfg.WarpRotateURL,
					Token:       cfg.WarpRotateToken,
					Cooldown:    cfg.WarpRotateCooldown,
					VerifyTrace: cfg.WarpVerifyTrace,
				}
				if cfg.WarpVerifyTrace {
					opts.OnTraceVerified = func(ip string) {
						if logger != nil {
							logger.Info("warp trace verified", "warp", "on", "ip", ip)
						}
					}
				}
				return warp.NewControlProvider(opts), nil
			}
			warnTraceIgnored()
			return warp.New(cfg.WarpRotateCommand, lookupPublicIP), nil
		default:
			return nil, fmt.Errorf("unsupported warp rotate mode %q", cfg.WarpRotateMode)
		}
	case config.EgressSourceManual:
		warnTraceIgnored()
		return manual.New(cfg.ManualProxyFile), nil
	default:
		return nil, fmt.Errorf("unsupported egress source %q", cfg.EgressSource)
	}
}

func lookupPublicIP(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.ipify.org", nil)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", fmt.Errorf("lookup public ip: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("lookup public ip: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return "", fmt.Errorf("lookup public ip: %w", err)
	}
	ip := strings.TrimSpace(string(body))
	if ip == "" {
		return "", errors.New("lookup public ip: empty response")
	}
	return ip, nil
}

func configSlogLevel(level config.LogLevel) slog.Level {
	switch level {
	case config.LogLevelDebug:
		return slog.LevelDebug
	case config.LogLevelWarn:
		return slog.LevelWarn
	case config.LogLevelError:
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
