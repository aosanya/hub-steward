package agencies

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const SystemTagName = "all"

var _ Tags = (*registry)(nil)

var (
	ErrTagInvalid   = errors.New("agencies: a tag needs an instance and a name")
	ErrTagNameTaken = errors.New("agencies: a tag with that name already exists in this instance")
	ErrTagNotFound  = errors.New("agencies: tag not found in this instance")
	ErrSystemTag    = errors.New("agencies: the system tag all cannot be renamed or deleted")
	ErrTagInUse     = errors.New("agencies: the tag is still carried")
)

type TagCarriers struct {
	Groups   int `json:"groups"`
	Rows     int `json:"rows"`
	Backlogs int `json:"backlogs"`
}

func (c TagCarriers) any() bool {
	return c.Groups > 0 || c.Rows > 0 || c.Backlogs > 0
}

type CountedTag struct {
	Tag
	TagCarriers
}

type TagInUseError TagCarriers

func (e *TagInUseError) Error() string {
	return fmt.Sprintf("agencies: the tag is still carried by %d group(s), %d row(s) and %d backlog(s)", e.Groups, e.Rows, e.Backlogs)
}

func (e *TagInUseError) Is(target error) bool { return target == ErrTagInUse }

type Tag struct {
	ID         string    `json:"id"`
	InstanceID string    `json:"instance_id"`
	Name       string    `json:"name"`
	System     bool      `json:"system"`
	CreatedAt  time.Time `json:"created_at"`
}

type TagRowCounter func(ctx context.Context, instanceID, tagID string) (int, error)

type TagBacklogCounter func(ctx context.Context, instanceID, tagID string) (int, error)

type Tags interface {
	ListTags(ctx context.Context, instanceID string) ([]Tag, error)
	CreateTag(ctx context.Context, instanceID, name string) (Tag, error)
	RenameTag(ctx context.Context, instanceID, tagID, name string) (Tag, error)
	DeleteTag(ctx context.Context, instanceID, tagID string) error
	GiveGroupTag(ctx context.Context, instanceID, groupID, tagID string) error
	TakeGroupTag(ctx context.Context, instanceID, groupID, tagID string) error
	GroupTags(ctx context.Context, instanceID, groupID string) ([]Tag, error)
	ListCountedTags(ctx context.Context, instanceID string) ([]CountedTag, error)
}

type tagRow struct {
	ID         string `gorm:"primaryKey"`
	InstanceID string `gorm:"uniqueIndex:agency_tags_instance_name"`
	Name       string `gorm:"uniqueIndex:agency_tags_instance_name"`
	System     bool
	CreatedAt  time.Time
}

func (tagRow) TableName() string { return "agency_tags" }

func migrateTags(db *gorm.DB) error {
	return db.AutoMigrate(&tagRow{})
}

func WithTagRowCounter(count TagRowCounter) Option {
	return func(r *registry) { r.tagRows = count }
}

func WithTagBacklogCounter(count TagBacklogCounter) Option {
	return func(r *registry) { r.tagBacklogs = count }
}

func tagOf(row tagRow) Tag {
	return Tag{ID: row.ID, InstanceID: row.InstanceID, Name: row.Name, System: row.System, CreatedAt: row.CreatedAt}
}

func (r *registry) ensureSystemTag(ctx context.Context, instanceID string) error {
	row := tagRow{ID: uuid.New().String(), InstanceID: instanceID, Name: SystemTagName, System: true, CreatedAt: time.Now().UTC()}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func (r *registry) tagsOfKnownInstance(ctx context.Context, instanceID string) error {
	if blank(instanceID) {
		return ErrInstanceNotFound
	}
	if _, err := r.readInstance(ctx, instanceID); err != nil {
		return err
	}
	return r.ensureSystemTag(ctx, instanceID)
}

func (r *registry) ListTags(ctx context.Context, instanceID string) ([]Tag, error) {
	if err := r.tagsOfKnownInstance(ctx, instanceID); err != nil {
		return nil, err
	}
	var rows []tagRow
	err := r.db.WithContext(ctx).Where("instance_id = ?", instanceID).
		Order("system DESC, lower(name), name").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]Tag, 0, len(rows))
	for _, row := range rows {
		out = append(out, tagOf(row))
	}
	return out, nil
}

func (r *registry) nameTaken(ctx context.Context, instanceID, name, exceptID string) (bool, error) {
	var taken int64
	err := r.db.WithContext(ctx).Model(&tagRow{}).
		Where("instance_id = ? AND lower(name) = lower(?) AND id <> ?", instanceID, name, exceptID).
		Count(&taken).Error
	return taken > 0, err
}

func (r *registry) CreateTag(ctx context.Context, instanceID, name string) (Tag, error) {
	name = strings.TrimSpace(name)
	if blank(instanceID, name) {
		return Tag{}, ErrTagInvalid
	}
	if err := r.tagsOfKnownInstance(ctx, instanceID); err != nil {
		return Tag{}, err
	}
	taken, err := r.nameTaken(ctx, instanceID, name, "")
	if err != nil {
		return Tag{}, err
	}
	if taken {
		return Tag{}, ErrTagNameTaken
	}
	row := tagRow{ID: uuid.New().String(), InstanceID: instanceID, Name: name, CreatedAt: time.Now().UTC()}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return Tag{}, err
	}
	return tagOf(row), nil
}

func (r *registry) findTag(ctx context.Context, instanceID, tagID string) (tagRow, error) {
	var rows []tagRow
	err := r.db.WithContext(ctx).Where("instance_id = ? AND id = ?", instanceID, tagID).Limit(1).Find(&rows).Error
	if err != nil {
		return tagRow{}, err
	}
	if len(rows) == 0 {
		return tagRow{}, ErrTagNotFound
	}
	return rows[0], nil
}

func (r *registry) RenameTag(ctx context.Context, instanceID, tagID, name string) (Tag, error) {
	name = strings.TrimSpace(name)
	if blank(instanceID, name) {
		return Tag{}, ErrTagInvalid
	}
	if err := r.tagsOfKnownInstance(ctx, instanceID); err != nil {
		return Tag{}, err
	}
	row, err := r.findTag(ctx, instanceID, tagID)
	if err != nil {
		return Tag{}, err
	}
	if row.System {
		return Tag{}, ErrSystemTag
	}
	taken, err := r.nameTaken(ctx, instanceID, name, row.ID)
	if err != nil {
		return Tag{}, err
	}
	if taken {
		return Tag{}, ErrTagNameTaken
	}
	row.Name = name
	if err := r.db.WithContext(ctx).Model(&tagRow{}).Where("id = ?", row.ID).Update("name", name).Error; err != nil {
		return Tag{}, err
	}
	return tagOf(row), nil
}

func (r *registry) rowsCarrying(ctx context.Context, instanceID, tagID string) (int, error) {
	if r.tagRows == nil {
		return 0, nil
	}
	return r.tagRows(ctx, instanceID, tagID)
}

func (r *registry) backlogsCarrying(ctx context.Context, instanceID, tagID string) (int, error) {
	if r.tagBacklogs == nil {
		return 0, nil
	}
	return r.tagBacklogs(ctx, instanceID, tagID)
}

func (r *registry) DeleteTag(ctx context.Context, instanceID, tagID string) error {
	if err := r.tagsOfKnownInstance(ctx, instanceID); err != nil {
		return err
	}
	row, err := r.findTag(ctx, instanceID, tagID)
	if err != nil {
		return err
	}
	if row.System {
		return ErrSystemTag
	}
	outside, err := r.carriersOutsideRegistry(ctx, instanceID, row.ID)
	if err != nil {
		return err
	}
	defer r.tenantChanged(instanceID)
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		carriers, err := withGroupsCarrying(tx, instanceID, row.ID, outside)
		if err != nil {
			return err
		}
		if carriers.any() {
			inUse := TagInUseError(carriers)
			return &inUse
		}
		return tx.Where("instance_id = ? AND id = ?", instanceID, row.ID).Delete(&tagRow{}).Error
	})
}

func (r *registry) carriersOutsideRegistry(ctx context.Context, instanceID, tagID string) (TagCarriers, error) {
	rows, err := r.rowsCarrying(ctx, instanceID, tagID)
	if err != nil {
		return TagCarriers{}, err
	}
	backlogs, err := r.backlogsCarrying(ctx, instanceID, tagID)
	if err != nil {
		return TagCarriers{}, err
	}
	return TagCarriers{Rows: rows, Backlogs: backlogs}, nil
}

func withGroupsCarrying(db *gorm.DB, instanceID, tagID string, carriers TagCarriers) (TagCarriers, error) {
	var groups int64
	if err := db.Model(&groupTagRow{}).Where("instance_id = ? AND tag_id = ?", instanceID, tagID).Count(&groups).Error; err != nil {
		return TagCarriers{}, err
	}
	carriers.Groups = int(groups)
	return carriers, nil
}

func (r *registry) ListCountedTags(ctx context.Context, instanceID string) ([]CountedTag, error) {
	tags, err := r.ListTags(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	out := make([]CountedTag, 0, len(tags))
	for _, tag := range tags {
		outside, err := r.carriersOutsideRegistry(ctx, instanceID, tag.ID)
		if err != nil {
			return nil, err
		}
		carriers, err := withGroupsCarrying(r.db.WithContext(ctx), instanceID, tag.ID, outside)
		if err != nil {
			return nil, err
		}
		out = append(out, CountedTag{Tag: tag, TagCarriers: carriers})
	}
	return out, nil
}
