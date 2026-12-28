package bootstrap

import (
	"context"

	"github.com/maxtanforge/go-frame/app"
	appconfig "github.com/maxtanforge/go-frame/app/config"
	redisconfig "github.com/maxtanforge/go-frame/app/config/redis"
	"github.com/maxtanforge/go-frame/app/resource"
	"github.com/maxtanforge/go-frame/config"
	"github.com/maxtanforge/go-frame/database"
	"github.com/maxtanforge/go-frame/database/mysql"
	"github.com/maxtanforge/go-frame/database/postgres"
	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/redis"
)

type resources struct {
	database *resource.Resource[*database.DB]
	cache    *resource.Resource[*redis.Pool]
}

// dependencies contains borrowed values, valid until application shutdown.
// A nil field means the corresponding optional dependency is not configured.
type dependencies struct {
	Database *database.DB
	Cache    *redis.Pool
}

type managedResource interface {
	Hook() app.Hook
	Probe(context.Context) error
}

type resourcePlan struct {
	owned     resources
	hooks     []app.Hook
	checks    []health.Check
	dependsOn []string
}

// Register each enabled handle once. Value resolution stays strongly typed.
func (r resources) plan() resourcePlan {
	p := resourcePlan{owned: r}
	add := func(res managedResource) {
		hook := res.Hook()
		p.hooks = append(p.hooks, hook)
		p.checks = append(p.checks, health.Check{Name: hook.Name, Probe: res.Probe})
		p.dependsOn = append(p.dependsOn, hook.Name)
	}
	if r.database != nil {
		add(r.database)
	}
	if r.cache != nil {
		add(r.cache)
	}
	return p
}

func (r resources) resolve() (dependencies, error) {
	var deps dependencies
	var err error
	if r.database != nil {
		deps.Database, err = r.database.Value()
		if err != nil {
			return dependencies{}, err
		}
	}
	if r.cache != nil {
		deps.Cache, err = r.cache.Value()
		if err != nil {
			return dependencies{}, err
		}
	}
	return deps, nil
}

// Declare dependencies explicitly: app compiles startup before serving.
func (p resourcePlan) compositionHook(compose func(context.Context, dependencies, *app.Cleanup) error) app.Hook {
	var cleanup app.Cleanup
	return app.Hook{Name: "compose", DependsOn: p.dependsOn, Stop: cleanup.Stop, Start: func(ctx context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		deps, err := p.owned.resolve()
		if err != nil {
			return err
		}
		return compose(ctx, deps, &cleanup)
	}}
}

// Construction is lazy: app starts/probes resources before serving and closes
// them in reverse order after HTTP drain, including startup rollback.
func newResources(cfg runtimeSettings) (resources, error) {
	var owned resources
	if cfg.databaseEnabled() {
		open, err := databaseOpener(cfg.Database)
		if err != nil {
			return resources{}, err
		}
		db, err := resource.New(resource.Options[*database.DB]{
			Name:  "database",
			Open:  open,
			Probe: func(ctx context.Context, db *database.DB) error { return db.Ping(ctx) },
			Close: func(_ context.Context, db *database.DB) error { return db.Close() },
		})
		if err != nil {
			return resources{}, err
		}
		owned.database = db
	}
	if cfg.redisEnabled() {
		cache, err := resource.New(resource.Options[*redis.Pool]{
			Name: "redis",
			Open: func(context.Context) (*redis.Pool, error) {
				opts, err := redisconfig.Options(cfg.Redis)
				if err != nil {
					return nil, err
				}
				return redis.Open(opts)
			},
			Probe: func(ctx context.Context, cache *redis.Pool) error { return cache.Ping(ctx) },
			Close: func(_ context.Context, cache *redis.Pool) error { return cache.Close() },
		})
		if err != nil {
			return resources{}, err
		}
		owned.cache = cache
	}
	return owned, nil
}

// Preflight and startup select the same adapter. Only the resource hook
// invokes the returned opener, so inspection never parses a DSN or dials.
func databaseOpener(cfg appconfig.DatabaseConfig) (func(context.Context) (*database.DB, error), error) {
	pool := database.Options{
		MaxOpenConns: cfg.MaxOpenConns, MaxIdleConns: cfg.MaxIdleConns,
		ConnMaxIdleTime: cfg.ConnMaxIdleTime, ConnMaxLifetime: cfg.ConnMaxLifetime,
	}
	switch cfg.Driver {
	case "mysql":
		return func(context.Context) (*database.DB, error) {
			return mysql.Open(mysql.Options{DSN: cfg.URL, Pool: pool})
		}, nil
	case "postgres":
		return func(context.Context) (*database.DB, error) {
			return postgres.Open(postgres.Options{DSN: cfg.URL, Pool: pool})
		}, nil
	default:
		return nil, config.Invalid("driver", config.RuleChoice)
	}
}
