package notifications

import (
	"context"
	"errors"
	"os"
	"strings"

	"go.laravel.com/config"
)

type TransactionalNotificationQueue struct{}

func NewTransactionalNotificationQueue() *TransactionalNotificationQueue {
	return &TransactionalNotificationQueue{}
}

// ConnectionFor resolves the transactional notification queue connection from app config.
func (TransactionalNotificationQueue) ConnectionFor(ctx context.Context) (string, error) {
	cfg := config.From(ctx)
	defaultConn := strings.TrimSpace(cfg.Queue.Default)
	if defaultConn == "d1" || defaultConn == "d1-staging" {
		return defaultConn, nil
	}
	var dbQueueConn string
	if qc, ok := cfg.Queue.Connections["database"]; ok {
		dbQueueConn = strings.TrimSpace(qc.Connection)
	}
	defaultDBConn := strings.TrimSpace(cfg.Database.Default)
	if dbQueueConn != "" && defaultDBConn != "" && dbQueueConn != defaultDBConn {
		return "", errors.New("Financial notifications require the database queue on the application database.")
	}
	return "database", nil
}

func (TransactionalNotificationQueue) Connection() (string, error) {
	defaultConn := strings.TrimSpace(os.Getenv("QUEUE_CONNECTION"))
	if defaultConn == "d1" || defaultConn == "d1-staging" {
		return defaultConn, nil
	}
	dbQueueConn := strings.TrimSpace(os.Getenv("DB_QUEUE_CONNECTION"))
	defaultDBConn := strings.TrimSpace(os.Getenv("DB_CONNECTION"))
	if dbQueueConn != "" && defaultDBConn != "" && dbQueueConn != defaultDBConn {
		return "", errors.New("Financial notifications require the database queue on the application database.")
	}
	return "database", nil
}
