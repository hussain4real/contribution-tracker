package notifications

import (
	"errors"
	"os"
	"strings"
)

type TransactionalNotificationQueue struct{}

func NewTransactionalNotificationQueue() *TransactionalNotificationQueue {
	return &TransactionalNotificationQueue{}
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
