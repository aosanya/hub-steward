package scopedsettings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"wakalaserver/internal/memberpin"
)

type Scope string

const (
	Group Scope = "group"
	Seat  Scope = "seat"
	Task  Scope = "task"
)

const (
	MarkingAIHelp       = "aiHelp"
	MarkingByHand       = "byHand"
	WrongAnotherChance  = "anotherChance"
	WrongArchived       = "archived"
	DefaultChances      = 2
	DefaultKeepFileDays = 30
	MinChances          = 1
	MaxChances          = 10
	MinKeepFileDays     = 1
	MaxKeepFileDays     = 365
	fromDefault         = "default"
)

var (
	ErrNoInstance = errors.New("scopedsettings: an instance is required")
	ErrInvalid    = errors.New("scopedsettings: invalid setting")
)

func ParseScope(name string) (Scope, bool) {
	switch s := Scope(name); s {
	case Group, Seat, Task, School:
		return s, true
	}
	return "", false
}

type Ref struct {
	Scope Scope
	ID    string
}

type Field[T any] struct {
	Set   bool
	Value *T
}

func (f *Field[T]) UnmarshalJSON(raw []byte) error {
	f.Set = true
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		f.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	f.Value = &v
	return nil
}

type Patch struct {
	Marking        Field[string]   `json:"marking"`
	Wrong          Field[string]   `json:"wrong"`
	Chances        Field[int]      `json:"chances"`
	KeepFileDays   Field[int]      `json:"keepFileDays"`
	SubmitsOwnWork Field[bool]     `json:"submitsOwnWork"`
	PinLength      Field[int]      `json:"pinLength"`
	PenColours     Field[[]string] `json:"penColours"`
}

func ParsePatch(raw []byte) (Patch, error) {
	var p Patch
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		if errors.Is(err, ErrInvalid) {
			return Patch{}, err
		}
		return Patch{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return p, nil
}

func (p Patch) Validate(scope Scope) error {
	if scope == School {
		if err := p.onlyPenColours(); err != nil {
			return err
		}
	}
	if v := p.Marking.Value; v != nil && *v != MarkingAIHelp && *v != MarkingByHand {
		return fmt.Errorf("%w: marking is %s or %s", ErrInvalid, MarkingAIHelp, MarkingByHand)
	}
	if v := p.Wrong.Value; v != nil && *v != WrongAnotherChance && *v != WrongArchived {
		return fmt.Errorf("%w: wrong is %s or %s", ErrInvalid, WrongAnotherChance, WrongArchived)
	}
	if v := p.Chances.Value; v != nil && (*v < MinChances || *v > MaxChances) {
		return fmt.Errorf("%w: chances is %d to %d", ErrInvalid, MinChances, MaxChances)
	}
	if v := p.KeepFileDays.Value; v != nil && (*v < MinKeepFileDays || *v > MaxKeepFileDays) {
		return fmt.Errorf("%w: keepFileDays is %d to %d", ErrInvalid, MinKeepFileDays, MaxKeepFileDays)
	}
	if p.SubmitsOwnWork.Set && scope == Task {
		return fmt.Errorf("%w: submitsOwnWork is for a group or a seat", ErrInvalid)
	}
	if p.PinLength.Set && scope != Group {
		return fmt.Errorf("%w: pinLength is for a group", ErrInvalid)
	}
	if v := p.PinLength.Value; v != nil && (*v < memberpin.MinPINLength || *v > memberpin.MaxPINLength) {
		return fmt.Errorf("%w: pinLength is %d to %d", ErrInvalid, memberpin.MinPINLength, memberpin.MaxPINLength)
	}
	return validatePenColours(p.PenColours.Value)
}

type Values struct {
	Marking        *string   `json:"marking"`
	Wrong          *string   `json:"wrong"`
	Chances        *int      `json:"chances"`
	KeepFileDays   *int      `json:"keepFileDays"`
	SubmitsOwnWork *bool     `json:"submitsOwnWork"`
	PinLength      *int      `json:"pinLength"`
	PenColours     *[]string `json:"penColours"`
}

type Resolved struct {
	Marking        string            `json:"marking"`
	Wrong          string            `json:"wrong"`
	Chances        int               `json:"chances"`
	KeepFileDays   int               `json:"keepFileDays"`
	SubmitsOwnWork bool              `json:"submitsOwnWork"`
	PinLength      int               `json:"pinLength"`
	PenColours     []string          `json:"penColours"`
	From           map[string]string `json:"from"`
}

type settingRow struct {
	InstanceID     string `gorm:"primaryKey"`
	Scope          string `gorm:"primaryKey"`
	ScopeID        string `gorm:"primaryKey"`
	Marking        *string
	Wrong          *string
	Chances        *int
	KeepFileDays   *int
	SubmitsOwnWork *bool
	PinLength      *int
	PenColours     *[]string `gorm:"serializer:json"`
	UpdatedAt      time.Time
}

func (settingRow) TableName() string { return "scoped_settings" }

func (r settingRow) values() Values {
	return Values{Marking: r.Marking, Wrong: r.Wrong, Chances: r.Chances, KeepFileDays: r.KeepFileDays, SubmitsOwnWork: r.SubmitsOwnWork, PinLength: r.PinLength, PenColours: r.PenColours}
}

func apply[T any](into **T, f Field[T]) {
	if f.Set {
		*into = f.Value
	}
}

func (r *settingRow) apply(p Patch) {
	apply(&r.Marking, p.Marking)
	apply(&r.Wrong, p.Wrong)
	apply(&r.Chances, p.Chances)
	apply(&r.KeepFileDays, p.KeepFileDays)
	apply(&r.SubmitsOwnWork, p.SubmitsOwnWork)
	apply(&r.PinLength, p.PinLength)
	apply(&r.PenColours, p.PenColours)
}

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) (*Store, error) {
	if err := db.AutoMigrate(&settingRow{}); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Row(ctx context.Context, instanceID string, scope Scope, id string) (Values, error) {
	row, err := loadRow(s.db.WithContext(ctx), instanceID, scope, id)
	return row.values(), err
}

func loadRow(tx *gorm.DB, instanceID string, scope Scope, id string) (settingRow, error) {
	var rows []settingRow
	err := tx.Where("instance_id = ? AND scope = ? AND scope_id = ?", instanceID, string(scope), id).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return settingRow{InstanceID: instanceID, Scope: string(scope), ScopeID: id}, err
	}
	return rows[0], nil
}

func (s *Store) Put(ctx context.Context, instanceID string, scope Scope, id string, p Patch) (Values, error) {
	if instanceID == "" {
		return Values{}, ErrNoInstance
	}
	if id == "" {
		return Values{}, fmt.Errorf("%w: an id is required", ErrInvalid)
	}
	if err := p.Validate(scope); err != nil {
		return Values{}, err
	}
	var saved settingRow
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		saved, err = savePatch(tx, instanceID, scope, id, p)
		return err
	})
	return saved.values(), err
}

func savePatch(tx *gorm.DB, instanceID string, scope Scope, id string, p Patch) (settingRow, error) {
	row, err := loadRow(tx, instanceID, scope, id)
	if err != nil {
		return row, err
	}
	row.apply(p)
	row.UpdatedAt = time.Now().UTC()
	return row, tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Store) TurnOffForGroup(ctx context.Context, instanceID, groupID string, seatIDs []string) error {
	if instanceID == "" {
		return ErrNoInstance
	}
	if groupID == "" {
		return fmt.Errorf("%w: a group is required", ErrInvalid)
	}
	off := false
	p := Patch{SubmitsOwnWork: Field[bool]{Set: true, Value: &off}}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := savePatch(tx, instanceID, Group, groupID, p); err != nil {
			return err
		}
		for _, seat := range seatIDs {
			if _, err := savePatch(tx, instanceID, Seat, seat, p); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Resolve(ctx context.Context, instanceID string, narrowestFirst []Ref) (Resolved, error) {
	layers := make([]layer, 0, len(narrowestFirst))
	for _, ref := range narrowestFirst {
		row, err := loadRow(s.db.WithContext(ctx), instanceID, ref.Scope, ref.ID)
		if err != nil {
			return Resolved{}, err
		}
		layers = append(layers, layer{scope: ref.Scope, values: row.values()})
	}
	return resolveLayers(layers), nil
}

type layer struct {
	scope  Scope
	values Values
}

func pick[T any](layers []layer, get func(Values) *T, fallback T) (T, string) {
	for _, l := range layers {
		if v := get(l.values); v != nil {
			return *v, string(l.scope)
		}
	}
	return fallback, fromDefault
}

func resolveLayers(layers []layer) Resolved {
	r := Resolved{From: map[string]string{}}
	r.Marking, r.From["marking"] = pick(layers, func(v Values) *string { return v.Marking }, MarkingAIHelp)
	r.Wrong, r.From["wrong"] = pick(layers, func(v Values) *string { return v.Wrong }, WrongAnotherChance)
	r.Chances, r.From["chances"] = pick(layers, func(v Values) *int { return v.Chances }, DefaultChances)
	r.KeepFileDays, r.From["keepFileDays"] = pick(layers, func(v Values) *int { return v.KeepFileDays }, DefaultKeepFileDays)
	r.SubmitsOwnWork, r.From["submitsOwnWork"] = pick(layers, func(v Values) *bool { return v.SubmitsOwnWork }, true)
	r.PinLength, r.From["pinLength"] = pick(layers, func(v Values) *int { return v.PinLength }, memberpin.DefaultPINLength)
	r.PenColours, r.From["penColours"] = pick(layers, func(v Values) *[]string { return v.PenColours }, slices.Clone(unsetPenColours))
	return r
}
