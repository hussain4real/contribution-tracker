package tests

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"sync"

	pdf "github.com/spatie/laravel-pdf-go"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"app/bootstrap"
)

// Cache only the migrated, unseeded image. RefreshDatabase still creates a
// separate pool and rollback transaction for each client.
var migratedImage = sync.OnceValues(func() ([]byte, error) {
	opts := bootstrap.Options()
	useFakePDF(&opts, &pdf.FakeDriver{})
	opts.Env = config.NewEnv(testVariables).With(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)})
	app, err := laravel.New(opts)
	if err != nil {
		return nil, err
	}
	defer app.Close()
	ctx := app.Context(context.Background())
	if err := app.Call(ctx, console.New(nil, io.Discard, io.Discard), "migrate"); err != nil {
		return nil, err
	}
	database := db.From(ctx)
	var image []byte
	err = sqliteConnection(database.Pool(), func(conn imageConnection) error {
		var err error
		image, err = conn.Serialize()
		return err
	})
	return image, err
})

type sqliteDriver interface {
	db.Driver
	CommitRejected(error) bool
}

type templateDriver struct{ sqliteDriver }

func (d templateDriver) Open(cfg db.Config) (*sql.DB, db.Dialect, error) {
	if cfg.URL != "sqlite::memory:" || !cfg.StatementSavepoints {
		return d.sqliteDriver.Open(cfg)
	}
	image, err := migratedImage()
	if err != nil {
		return nil, 0, err
	}
	pool, dialect, err := d.sqliteDriver.Open(cfg)
	if err != nil {
		return nil, 0, err
	}
	if err := sqliteConnection(pool, func(c imageConnection) error { return c.Deserialize(image) }); err != nil {
		pool.Close()
		return nil, 0, err
	}
	return pool, dialect, nil
}

type imageConnection interface {
	Serialize() ([]byte, error)
	Deserialize([]byte) error
}

func sqliteConnection(pool *sql.DB, run func(imageConnection) error) error {
	conn, err := pool.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(raw any) error {
		c, ok := raw.(imageConnection)
		if !ok {
			return fmt.Errorf("SQLite test database: %T cannot copy the migrated schema", raw)
		}
		return run(c)
	})
}
