package repository

import (
	"context"
	"fmt"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Aakash-Gupta101/helpdesk-ai/migrations"
)

// Connect runs the SQL migrations, then opens the GORM connection pool.
func Connect(databaseURL string) (*gorm.DB, error) {
	if err := migrations.Up(databaseURL); err != nil {
		return nil, err
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{
		TranslateError: true, // turns unique-constraint errors into gorm.ErrDuplicatedKey
		Logger:         logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return db, nil
}

// Store groups every repository. Services use it so they can run
// several repository calls inside one database transaction.
type Store struct {
	db       *gorm.DB
	Users    UserRepository
	Tokens   TokenRepository
	Tickets  TicketRepository
	Messages MessageRepository
	KB       KBRepository
	Drafts   DraftRepository
	Stats    StatsRepository
}

func NewStore(db *gorm.DB) *Store {
	return &Store{
		db:       db,
		Users:    &userRepository{db: db},
		Tokens:   &tokenRepository{db: db},
		Tickets:  &ticketRepository{db: db},
		Messages: &messageRepository{db: db},
		KB:       &kbRepository{db: db},
		Drafts:   &draftRepository{db: db},
		Stats:    &statsRepository{db: db},
	}
}

// Tx runs fn inside one transaction. If fn returns an error, every write
// made through the tx store is rolled back; otherwise all are committed.
func (s *Store) Tx(ctx context.Context, fn func(tx *Store) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewStore(tx))
	})
}

// Ping checks that the database answers. Used by /readyz.
func (s *Store) Ping(ctx context.Context) error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}
