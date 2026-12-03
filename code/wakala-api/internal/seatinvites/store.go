package seatinvites

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Pending struct {
	InstanceID   string
	InvitationID string
	GroupID      string
	KindID       string
	Email        string
}

type pendingRow struct {
	InstanceID   string `gorm:"primaryKey"`
	InvitationID string `gorm:"primaryKey"`
	GroupID      string `gorm:"index"`
	KindID       string
	Email        string
	CreatedAt    time.Time
}

func (pendingRow) TableName() string { return "pending_seat_invitations" }

var ErrNotFound = errors.New("seatinvites: no pending seat invitation")

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) (*Store, error) {
	if err := db.AutoMigrate(&pendingRow{}); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Record(ctx context.Context, p Pending) error {
	row := pendingRow{InstanceID: p.InstanceID, InvitationID: p.InvitationID, GroupID: p.GroupID, KindID: p.KindID, Email: p.Email, CreatedAt: time.Now().UTC()}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Store) Get(ctx context.Context, instanceID, invitationID string) (Pending, error) {
	var rows []pendingRow
	err := s.db.WithContext(ctx).Where("instance_id = ? AND invitation_id = ?", instanceID, invitationID).Limit(1).Find(&rows).Error
	if err != nil {
		return Pending{}, err
	}
	if len(rows) == 0 {
		return Pending{}, ErrNotFound
	}
	return pendingOf(rows[0]), nil
}

func (s *Store) ForGroup(ctx context.Context, instanceID, groupID string) ([]Pending, error) {
	var rows []pendingRow
	err := s.db.WithContext(ctx).Where("instance_id = ? AND group_id = ?", instanceID, groupID).Order("created_at, invitation_id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]Pending, len(rows))
	for i, row := range rows {
		out[i] = pendingOf(row)
	}
	return out, nil
}

func (s *Store) Remove(ctx context.Context, instanceID, invitationID string) error {
	return s.db.WithContext(ctx).Where("instance_id = ? AND invitation_id = ?", instanceID, invitationID).Delete(&pendingRow{}).Error
}

func pendingOf(row pendingRow) Pending {
	return Pending{InstanceID: row.InstanceID, InvitationID: row.InvitationID, GroupID: row.GroupID, KindID: row.KindID, Email: row.Email}
}
