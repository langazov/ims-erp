package service

import (
	"context"
	"time"

	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/repository"
)

// UseAuth connects the sign-in endpoints to Redis and the mail server.
func UseAuth(env *Env) (func(), error) {
	redis, err := repository.NewRedis(env.Config.Redis, env.Log)
	if err != nil {
		return nil, err
	}
	cache := redisClient{repository.NewCache(redis, "erp:"+env.Config.MongoDB.Database, env.Log)}
	env.API.UseAuth(auth.NewAuthService(
		auth.NewUserRepository(env.DB),
		auth.NewTokenService(&env.Config.Auth, cache, env.Log),
		auth.NewSessionService(cache, env.Log, env.Config.Auth.SessionTTL),
		repository.NewRateLimiter(redis, env.Log),
		env.API,
		auth.NewSMTPMailer(env.Config.SMTP, env.Config.App.PublicURL, env.Log),
		cache, &env.Config.Auth, env.Log,
	))
	return func() { _ = redis.Close() }, nil
}

type redisClient struct{ cache *repository.Cache }

func (c redisClient) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	return c.cache.Set(ctx, key, value, expiration)
}

func (c redisClient) Get(ctx context.Context, key string) (string, error) {
	return c.cache.Get(ctx, key)
}

func (c redisClient) Del(ctx context.Context, keys ...string) error {
	return c.cache.Delete(ctx, keys...)
}
