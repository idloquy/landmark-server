package database

import (
	"fmt"
	"crypto/tls"
	"crypto/rand"
	"context"
	"errors"
	"slices"
	"database/sql/driver"
	"crypto/sha256"
	"database/sql"
	"time"
	"math"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/idloquy/landmark-server/pkg/api"
)

var (
	ErrNoSuchMarkGroup = errors.New("no such mark group")
	ErrNoSuchMark = errors.New("no such mark")
)

// TODO: unit tests (for the final impl)
//  TODO: how the hell should we unit test it?

type MarkGroupID = uuid.UUID
type MarkID = uuid.UUID

type EditToken = api.EditToken

func generateEditToken() EditToken {
        var token [32]byte
        rand.Read(token[:])
        return EditToken(token)
}

type Bytes32 [32]byte

func (b Bytes32) Value() (driver.Value, error) {
	return b[:], nil
}

func (b *Bytes32) Scan(src any) error {
	bytes, ok := src.([]byte)
	if !ok {
		return fmt.Errorf("expected []byte, got %T", src)
	}

	if len(bytes) != 32 {
		return fmt.Errorf("expected 32 bytes, got %d", len(bytes))
	}

	copy(b[:], bytes)

	return nil
}

type Database interface {
	CreateMarkGroup(name string, marks []Mark) (MarkGroup, EditToken, error)
	DeleteMarkGroup(id MarkGroupID) error
	GetMarkGroup(id MarkGroupID) (MarkGroup, error)

	CreateMark(groupID MarkGroupID, latitude, longitude float64, description string) (Mark, error)
	DeleteMark(groupID MarkGroupID, id MarkID) error
	UpdateMark(groupID MarkGroupID, mark Mark) error

	Authenticate(groupID MarkGroupID, token EditToken) (bool, error)
}

type MarkGroup struct {
	ID MarkGroupID `gorm:"primaryKey:type:uuid;default:gen_random_uuid()"`
	Name string
	EditToken Bytes32
	Marks []Mark `gorm:"foreignKey:GroupID;constraint:OnDelete:CASCADE"`
}

type Mark struct {
	ID MarkID `gorm:"primaryKey;type:uuid;default:gen_random_uuid()"`
	Latitude float64
	Longitude float64
	Description string
	GroupID MarkGroupID `gorm:"constraint:OnDelete:CASCADE"`
}

type PostgresDatabase struct {
	db *gorm.DB
	retrier retrier
}

func NewPostgresDatabase(host, user, password, dbname string, port uint16, disableSSL bool) (*PostgresDatabase, error) {
	cfg, _:= pgx.ParseConfig("")
	cfg.Host = host
	cfg.User = user
	cfg.Password = password
	cfg.Database = dbname
	cfg.Port = port
	if disableSSL {
		cfg.TLSConfig = nil
	} else {
		cfg.TLSConfig = &tls.Config{
			InsecureSkipVerify: true,
		}
	}

	conn := stdlib.OpenDB(*cfg)
	pgCfg := postgres.Config {
		Conn: conn,
	}

	db, err := gorm.Open(postgres.New(pgCfg), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return nil, err
	}

	db.AutoMigrate(&MarkGroup{})
	db.AutoMigrate(&Mark{})

	return &PostgresDatabase{
		db: db,
		retrier: &postgresRetrier{},
	}, nil
}

func (db *PostgresDatabase) CreateMarkGroup(name string, marks []Mark) (MarkGroup, EditToken, error) {
	editToken := newEditToken()
	markGroup := MarkGroup {
		Name: name,
		Marks: marks,
		EditToken: sha256.Sum256(editToken[:]),
	}

	if res := db.db.Model(&MarkGroup{}).Clauses(clause.Returning{}).Create(&markGroup); res.Error != nil {
		return MarkGroup{}, [32]byte{}, res.Error
	}

	return markGroup, editToken, nil
}

func (db *PostgresDatabase) DeleteMarkGroup(id MarkGroupID) error {
	ctx := context.Background()

	var rowsAffected int
	err := db.retrier.retry(func() error {
		var err error
		rowsAffected, err = gorm.G[MarkGroup](db.db).Where("id = ?", id).Delete(ctx)
		return err
	})

	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNoSuchMarkGroup
	}

	return nil
}

func (db *PostgresDatabase) GetMarkGroup(id MarkGroupID) (MarkGroup, error) {
	ctx := context.Background()

	var markGroup MarkGroup
	err := db.retrier.retry(func() error {
		var err error
		markGroup, err = gorm.G[MarkGroup](db.db).Where("id = ?", id).Preload("Marks", nil).First(ctx)
		return err
	})

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return markGroup, ErrNoSuchMarkGroup
	}

	return markGroup, err
}

func (db *PostgresDatabase) CreateMark(groupID MarkGroupID, latitude, longitude float64, description string) (Mark, error) {
	mark := Mark{
		Latitude: latitude,
		Longitude: longitude,
		Description: description,
		GroupID: groupID,
	}

	if res := db.db.Model(&Mark{}).Clauses(clause.Returning{}).Create(&mark); res.Error != nil {
		if errors.Is(res.Error, gorm.ErrForeignKeyViolated) {
			return Mark{}, ErrNoSuchMarkGroup
		}
		return Mark{}, res.Error
	}
	return mark, nil
}

func (db *PostgresDatabase) DeleteMark(groupID MarkGroupID, id MarkID) error {
	ctx := context.Background()

	var rowsAffected int
	err := db.retrier.retry(func() error {
		return db.db.Transaction(func(db *gorm.DB) error {
			group, err := gorm.G[MarkGroup](db).Preload("Marks", nil).Where("id = ?", groupID).First(ctx)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrNoSuchMarkGroup
				}
			}

			if len(group.Marks) == 1 {
				_, err := gorm.G[MarkGroup](db).Where("id = ?").Delete(ctx)
				return err
			}

			rowsAffected, err = gorm.G[Mark](db).Where("group_id = ? AND id = ?", groupID, id).Delete(ctx)
			return err
		}, &sql.TxOptions{Isolation: sql.LevelSerializable})
	})

	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNoSuchMark
	}

	return nil
}

func (db *PostgresDatabase) UpdateMark(groupID MarkGroupID, mark Mark) error {
	ctx := context.Background()

	var rowsAffected int
	err := db.retrier.retry(func() error {
		var err error
		rowsAffected, err = gorm.G[Mark](db.db).Where("group_id = ? AND id = ?", groupID, mark.ID).Update(ctx, "description", mark.Description)
		return err
	})

	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNoSuchMark
	}

	return nil
}

func (db *PostgresDatabase) Authenticate(groupID MarkGroupID, token EditToken) (bool, error) {
	ctx := context.Background()

	var markGroup MarkGroup
	err := db.retrier.retry(func() error {
		var err error
		markGroup, err = gorm.G[MarkGroup](db.db).Where("id = ?", groupID).First(ctx)
		return err
	})

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, ErrNoSuchMarkGroup
		}
		return false, err
	}

	tokenHash := sha256.Sum256(token[:])
	return markGroup.EditToken == tokenHash, nil
}

type retrier interface {
	retry(f func() error) error
}

type postgresRetrier struct {
	maxRetries int
}

func (r *postgresRetrier) retry(f func() error) error {
	// serialization_failure, deadlock_detected
	immediateRetriableCodes := []string{"40001", "40P01"}
	// lock_not_available
	delayedRetriableCodes := []string{"55P03"}

	var err error
	for numRetries := 0; numRetries <= 3; numRetries++ {
		err = f()
		if err == nil {
			return nil
		}

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			return err
		}

		switch {
		case slices.Contains(immediateRetriableCodes, pgErr.Code):
		case slices.Contains(delayedRetriableCodes, pgErr.Code):
			if (numRetries == 3) {
				break
			}
			time.Sleep(time.Millisecond * time.Duration(500 * int(math.Pow(2.0, float64(numRetries)))))
		default:
			break
		}
	}
	return err
}
