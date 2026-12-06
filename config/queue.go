package config

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/hibiken/asynq"
)

const redisIOTimeout = 2 * time.Second

// NewAsynqRedisOpt membangun opsi koneksi Redis dengan timeout pendek agar
// API/Inspector tetap cepat merespons ketika Redis sedang tidak aktif.
func NewAsynqRedisOpt(env *Env) asynq.RedisClientOpt {
	return asynq.RedisClientOpt{
		Addr:         env.RedisAddr(),
		Password:     env.RedisPassword,
		DB:           env.RedisDB,
		DialTimeout:  redisIOTimeout,
		ReadTimeout:  redisIOTimeout,
		WriteTimeout: redisIOTimeout,
	}
}

func NewAsynqClient(env *Env) *asynq.Client {
	return asynq.NewClient(NewAsynqRedisOpt(env))
}

func NewAsynqInspector(env *Env) *asynq.Inspector {
	return asynq.NewInspector(NewAsynqRedisOpt(env))
}

// NewWorkerServer mengonfigurasi asynq.Server untuk memproses antrean notifikasi
// dengan shutdown timeout, retry backoff, dan logging terstruktur.
func NewWorkerServer(env *Env, logger *slog.Logger) *asynq.Server {
	if logger == nil {
		logger = slog.Default()
	}

	return asynq.NewServer(
		NewAsynqRedisOpt(env),
		asynq.Config{
			Concurrency: env.WorkerConcurrency,
			Queues: map[string]int{
				model.QueueNotifications: 1,
			},
			RetryDelayFunc: func(n int, _ error, _ *asynq.Task) time.Duration {
				return time.Duration(n+1) * 2 * time.Second
			},
			ShutdownTimeout: 10 * time.Second,
			Logger:          &asynqLogger{log: logger},
			ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
				taskID, _ := asynq.GetTaskID(ctx)
				queue, _ := asynq.GetQueueName(ctx)
				retried, _ := asynq.GetRetryCount(ctx)
				maxRetry, _ := asynq.GetMaxRetry(ctx)

				logger.Error("task_failed",
					slog.String("task_type", task.Type()),
					slog.String("task_id", taskID),
					slog.String("queue", queue),
					slog.Int("attempt", retried+1),
					slog.Int("max_retry", maxRetry),
					slog.String("error", err.Error()),
				)
			}),
		},
	)
}

type asynqLogger struct {
	log *slog.Logger
}

func (l *asynqLogger) Debug(args ...interface{}) {
	l.log.Debug(fmt.Sprint(args...))
}

func (l *asynqLogger) Info(args ...interface{}) {
	l.log.Info(fmt.Sprint(args...))
}

func (l *asynqLogger) Warn(args ...interface{}) {
	l.log.Warn(fmt.Sprint(args...))
}

func (l *asynqLogger) Error(args ...interface{}) {
	l.log.Error(fmt.Sprint(args...))
}

func (l *asynqLogger) Fatal(args ...interface{}) {
	l.log.Error(fmt.Sprint(args...))
	os.Exit(1)
}
