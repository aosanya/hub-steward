package memberpin

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	CodeLength   = 6
	codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	codeAttempts = 12
)

var (
	ErrBadPIN   = errors.New("memberpin: a PIN is four to six digits")
	ErrNoMember = errors.New("memberpin: no such member")
)

type row struct {
	SignInCode string `gorm:"primaryKey;size:16"`
	InstanceID string `gorm:"not null;uniqueIndex:member_pin_member"`
	MemberID   string `gorm:"not null;uniqueIndex:member_pin_member"`
	PinHash    string `gorm:"not null"`
	Locked     bool   `gorm:"not null"`
	UpdatedAt  time.Time
}

func (row) TableName() string { return "member_pin" }

type Record struct {
	SignInCode string
	InstanceID string
	MemberID   string
	Locked     bool
	pinHash    string
}

func (r Record) Matches(pin string) bool {
	return matchesHash(r.pinHash, pin)
}

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) (*Store, error) {
	if err := db.AutoMigrate(&row{}); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func NormalizeCode(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		if r == ' ' || r == '-' || r == '\t' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func newCode() (string, error) {
	out := make([]byte, CodeLength)
	limit := big.NewInt(int64(len(codeAlphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		out[i] = codeAlphabet[n.Int64()]
	}
	return string(out), nil
}

func (s *Store) Add(ctx context.Context, instanceID, memberID, pin string) (string, error) {
	if !ValidPIN(pin) {
		return "", ErrBadPIN
	}
	hash, err := hashPIN(pin)
	if err != nil {
		return "", err
	}
	for i := 0; i < codeAttempts; i++ {
		code, err := newCode()
		if err != nil {
			return "", err
		}
		taken, err := s.codeTaken(ctx, code)
		if err != nil {
			return "", err
		}
		if taken {
			continue
		}
		created := row{SignInCode: code, InstanceID: instanceID, MemberID: memberID, PinHash: hash, UpdatedAt: time.Now().UTC()}
		if err := s.db.WithContext(ctx).Create(&created).Error; err != nil {
			if again, _ := s.codeTaken(ctx, code); again {
				continue
			}
			return "", err
		}
		return code, nil
	}
	return "", errors.New("memberpin: no free sign-in code was found")
}

func (s *Store) codeTaken(ctx context.Context, code string) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&row{}).Where("sign_in_code = ?", code).Count(&n).Error
	return n > 0, err
}

func (s *Store) ByCode(ctx context.Context, code string) (Record, bool, error) {
	var rows []row
	if err := s.db.WithContext(ctx).Where("sign_in_code = ?", code).Limit(1).Find(&rows).Error; err != nil {
		return Record{}, false, err
	}
	if len(rows) == 0 {
		return Record{}, false, nil
	}
	return recordOf(rows[0]), true, nil
}

func (s *Store) ForMember(ctx context.Context, instanceID, memberID string) (Record, bool, error) {
	var rows []row
	err := s.db.WithContext(ctx).Where("instance_id = ? AND member_id = ?", instanceID, memberID).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return Record{}, false, err
	}
	return recordOf(rows[0]), true, nil
}

func (s *Store) Codes(ctx context.Context, instanceID string, memberIDs []string) (map[string]string, error) {
	codes := map[string]string{}
	if len(memberIDs) == 0 {
		return codes, nil
	}
	var rows []row
	if err := s.db.WithContext(ctx).Where("instance_id = ? AND member_id IN ?", instanceID, memberIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		codes[r.MemberID] = r.SignInCode
	}
	return codes, nil
}

func (s *Store) ReplaceCode(ctx context.Context, instanceID, memberID string) (string, error) {
	held, found, err := s.ForMember(ctx, instanceID, memberID)
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrNoMember
	}
	for i := 0; i < codeAttempts; i++ {
		code, err := newCode()
		if err != nil {
			return "", err
		}
		taken, err := s.codeTaken(ctx, code)
		if err != nil {
			return "", err
		}
		if taken {
			continue
		}
		err = s.db.WithContext(ctx).Model(&row{}).Where("sign_in_code = ?", held.SignInCode).
			Updates(map[string]any{"sign_in_code": code, "updated_at": time.Now().UTC()}).Error
		if err != nil {
			if again, _ := s.codeTaken(ctx, code); again {
				continue
			}
			return "", err
		}
		return code, nil
	}
	return "", errors.New("memberpin: no free sign-in code was found")
}

func recordOf(r row) Record {
	return Record{SignInCode: r.SignInCode, InstanceID: r.InstanceID, MemberID: r.MemberID, Locked: r.Locked, pinHash: r.PinHash}
}

func (s *Store) ReplacePIN(ctx context.Context, instanceID, memberID, pin string) (string, error) {
	if !ValidPIN(pin) {
		return "", ErrBadPIN
	}
	held, found, err := s.ForMember(ctx, instanceID, memberID)
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrNoMember
	}
	hash, err := hashPIN(pin)
	if err != nil {
		return "", err
	}
	err = s.db.WithContext(ctx).Model(&row{}).Where("sign_in_code = ?", held.SignInCode).
		Updates(map[string]any{"pin_hash": hash, "locked": false, "updated_at": time.Now().UTC()}).Error
	if err != nil {
		return "", err
	}
	return held.SignInCode, nil
}

func (s *Store) Lock(ctx context.Context, code string) error {
	return s.db.WithContext(ctx).Model(&row{}).Where("sign_in_code = ?", code).
		Updates(map[string]any{"locked": true, "updated_at": time.Now().UTC()}).Error
}

func (s *Store) DeleteForMember(ctx context.Context, memberID string) error {
	return s.db.WithContext(ctx).Where("member_id = ?", memberID).Delete(&row{}).Error
}
