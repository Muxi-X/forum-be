package dao

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/plugin/soft_delete"
)

// 茶评 榜单 对象

const (
	orderDirDesc = "DESC"
	orderDirAsc  = "ASC"
)

type SipScoreModel struct {
	ID             uint32 `gorm:"primarykey;index:idx_rank,priority:2;index:idx_latest,priority:2;index:idx_creator,priority:2"`
	CreatedAt      time.Time
	UpdatedAt      time.Time             `gorm:"index:idx_latest,priority:1"`
	DeletedAt      soft_delete.DeletedAt `gorm:"index;softDelete:nano"`
	LastModifiedBy uint32
	CreatorID      uint32 `gorm:"index:idx_creator,priority:1"`
	EntryCount     uint32 `gorm:"type:int unsigned;default:0"`

	// 冗余字段，用于排序
	CollectCount     uint32 `gorm:"type:int unsigned;default:0"`
	ParticipantCount uint32 `gorm:"type:int unsigned;default:0;index:idx_rank,priority:1"`

	// 是否被举报过多而被 ban 了
	IsReport bool `gorm:"index"`

	// 用户可编辑的字段
	Name        string `gorm:"index:idx_ft_search,class:FULLTEXT,option:WITH PARSER ngram,priority:1;type:varchar(100);not null"`
	Description string `gorm:"index:idx_ft_search,class:FULLTEXT,option:WITH PARSER ngram,priority:2;type:varchar(500)"`
	CoverImg    string `gorm:"type:varchar(255)"`
	Domain      string `gorm:"type:varchar(20);not null;index"`
	Category    string `gorm:"index:idx_ft_search,class:FULLTEXT,option:WITH PARSER ngram,priority:3;type:varchar(20);not null;index"`
}

func (SipScoreModel) TableName() string {
	return "sip_scores"
}

// Create ...
func (s *SipScoreModel) Create() error {
	return dao.DB.Create(s).Error
}

// Save ...
func (s *SipScoreModel) Save(tx ...*gorm.DB) error {
	db := dao.DB
	if len(tx) == 1 {
		db = tx[0]
	}

	return db.Save(s).Error
}

func (s *SipScoreModel) Delete(tx *gorm.DB) error {
	return tx.Delete(s).Error
}

func (s *SipScoreModel) Get(id uint32) error {
	return dao.DB.First(s, id).Error
}

func (s *SipScoreModel) BeReported() error {
	s.IsReport = true
	return s.Save()
}

type SipScoreInfo struct {
	ID        uint32
	CreatedAt string
	UpdatedAt string

	CreatorID uint32

	Name        string
	Description string
	CoverImg    string

	CollectCount     uint32
	ParticipantCount uint32
}

func (d *Dao) CreateSipScore(sipScore *SipScoreModel, tx ...*gorm.DB) (uint32, error) {
	db := d.getDB(tx...)
	err := db.Create(sipScore).Error
	return sipScore.ID, err
}

func (d *Dao) UpdateSipScore(id uint32, update map[string]interface{}, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	result := db.Model(&SipScoreModel{}).Where("id = ?", id).Updates(update)
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (d *Dao) GetSipScore(id uint32, tx ...*gorm.DB) (*SipScoreModel, error) {
	db := d.getDB(tx...)
	var sipScore SipScoreModel
	err := db.First(&sipScore, id).Error
	return &sipScore, err
}

func (d *Dao) IncrSipScoreEntryCount(id uint32, incr int64, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	result := db.Model(&SipScoreModel{}).Where("id = ?", id).UpdateColumn("entry_count", gorm.Expr("entry_count + ?", incr))

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (d *Dao) IncrSipScoreCollectCount(sipScoreID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	return db.Model(&SipScoreModel{}).Where("id = ?", sipScoreID).
		UpdateColumn("collect_count", gorm.Expr("collect_count + 1")).Error
}

func (d *Dao) DecrSipScoreCollectCount(sipScoreID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	return db.Model(&SipScoreModel{}).Where("id = ? AND collect_count > 0", sipScoreID).
		UpdateColumn("collect_count", gorm.Expr("collect_count - 1")).Error
}

func (d *Dao) IncrSipScoreParticipantCount(sipScoreID uint32, incr int64, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	result := db.Model(&SipScoreModel{}).Where("id = ?", sipScoreID).
		UpdateColumn("participant_count", gorm.Expr("participant_count + ?", incr))
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (d *Dao) DeleteSipScore(id uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	return db.Delete(&SipScoreModel{}, id).Error
}

func (d *Dao) ListSipScoreNewest(limit uint32, domain string, tx ...*gorm.DB) ([]*SipScoreModel, error) {
	return d.listSipScoreByTimeField(domain, "updated_at", orderDirDesc, limit, tx...)
}

func (d *Dao) ListSipScoreNewestWithCursor(lastID uint32, lastUpdatedAt time.Time, limit uint32, domain string, tx ...*gorm.DB) ([]*SipScoreModel, error) {
	return d.listSipScoreByTimeFieldWithCursor(domain, "updated_at", orderDirDesc, lastID, lastUpdatedAt, limit, tx...)
}

func (d *Dao) ListSipScoreHottest(limit uint32, domain string, tx ...*gorm.DB) ([]*SipScoreModel, error) {
	return d.listSipScoreByUintField(domain, "participant_count", orderDirDesc, limit, tx...)
}

func (d *Dao) SearchSipScore(keyword string, limit uint32, domain string) ([]*SipScoreModel, error) {
	var sipScores []*SipScoreModel
	db := d.applySipScoreSearch(d.DB.Model(&SipScoreModel{}), keyword, domain)
	err := db.Order("sip_scores.created_at DESC, sip_scores.id DESC").
		Limit(int(limit)).
		Find(&sipScores).Error
	return sipScores, err
}

func (d *Dao) SearchSipScoreWithCursor(keyword string, lastID uint32, lastCreatedAt time.Time, limit uint32, domain string) ([]*SipScoreModel, error) {
	var sipScores []*SipScoreModel
	db := d.applySipScoreSearch(d.DB.Model(&SipScoreModel{}), keyword, domain)
	err := db.Where("(sip_scores.created_at, sip_scores.id) < (?, ?)", lastCreatedAt, lastID).
		Order("sip_scores.created_at DESC, sip_scores.id DESC").
		Limit(int(limit)).
		Find(&sipScores).Error
	return sipScores, err
}

func (d *Dao) applySipScoreSearch(db *gorm.DB, keyword string, domain string) *gorm.DB {
	keyword = strings.TrimSpace(keyword)
	escapedKeyword := escapeLike(keyword)
	likeKeyword := "%" + escapedKeyword + "%"

	db = db.
		Distinct("sip_scores.*").
		Joins("LEFT JOIN sip_score_tags ON sip_score_tags.sip_score_id = sip_scores.id").
		Joins("LEFT JOIN tags ON tags.id = sip_score_tags.tag_id").
		Joins("LEFT JOIN sip_score_entries ON sip_score_entries.sip_score_id = sip_scores.id AND sip_score_entries.deleted_at = 0").
		Where("sip_scores.deleted_at = 0").
		Where(
			d.DB.
				Where("MATCH(sip_scores.name, sip_scores.description, sip_scores.category) AGAINST(? IN BOOLEAN MODE)", keyword).
				Or("sip_scores.name LIKE ? ESCAPE '\\\\'", likeKeyword).
				Or("sip_scores.description LIKE ? ESCAPE '\\\\'", likeKeyword).
				Or("sip_scores.category LIKE ? ESCAPE '\\\\'", likeKeyword).
				Or("tags.content LIKE ? ESCAPE '\\\\'", likeKeyword).
				Or("sip_score_entries.name LIKE ? ESCAPE '\\\\'", likeKeyword).
				Or("sip_score_entries.description LIKE ? ESCAPE '\\\\'", likeKeyword),
		)
	if domain != "" {
		db = db.Where("sip_scores.domain = ?", domain)
	}

	return db
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "%", "\\%")
	value = strings.ReplaceAll(value, "_", "\\_")
	return value
}

func (d *Dao) ListSipScoreHottestWithCursor(lastID uint32, lastCount uint32, limit uint32, domain string, tx ...*gorm.DB) ([]*SipScoreModel, error) {
	return d.listSipScoreByUintFieldWithCursor(domain, "participant_count", orderDirDesc, lastID, lastCount, limit, tx...)
}

func (d *Dao) ListSipScoreByCreator(userID uint32, domains []string, offset, limit, lastID uint32, pagination bool) ([]*SipScoreModel, error) {
	if limit == 0 {
		limit = 20
	}

	db := d.DB.Model(&SipScoreModel{}).Where("creator_id = ?", userID).
		Where("sip_scores.domain IN ?", domains).Order("id DESC")
	if pagination {
		db = db.Offset(int(offset)).Limit(int(limit))
		if lastID != 0 {
			db = db.Where("id < ?", lastID)
		}
	}

	var sipScores []*SipScoreModel
	err := db.Find(&sipScores).Error
	return sipScores, err
}

func (d *Dao) ListCollectedSipScoreByUser(userID uint32, domains []string, offset, limit, lastID uint32, pagination bool) ([]*SipScoreModel, error) {
	if limit == 0 {
		limit = 20
	}

	db := d.DB.Model(&SipScoreModel{}).
		Joins("JOIN collections ON collections.content_id = sip_scores.id AND collections.content_type = ? AND collections.user_id = ? AND collections.deleted_at = 0", 2, userID).
		Where("sip_scores.domain IN ?", domains).
		Order("collections.created_at DESC, collections.id DESC")
	if pagination {
		db = db.Offset(int(offset)).Limit(int(limit))
		if lastID != 0 {
			db = db.Where("sip_scores.id < ?", lastID)
		}
	}

	var sipScores []*SipScoreModel
	err := db.Find(&sipScores).Error
	return sipScores, err
}

func (d *Dao) listSipScoreByTimeFieldWithCursor(domain string, field string, orderDir string, lastID uint32, lastTime time.Time, limit uint32, tx ...*gorm.DB) ([]*SipScoreModel, error) {
	db := d.getDB(tx...)

	whereOp := ">"
	idOp := ">"
	order := field + " ASC, id ASC"
	if orderDir == orderDirDesc {
		whereOp = "<"
		idOp = "<"
		order = field + " DESC, id DESC"
	}

	if domain != "" {
		db = db.Where("domain = ?", domain)
	}

	var sipScores []*SipScoreModel
	err := db.Where(field+" "+whereOp+" ? OR ("+field+" = ? AND id "+idOp+" ?)", lastTime, lastTime, lastID).
		Order(order).Limit(int(limit)).Find(&sipScores).Error

	return sipScores, err
}

func (d *Dao) listSipScoreByTimeField(domain string, field string, orderDir string, limit uint32, tx ...*gorm.DB) ([]*SipScoreModel, error) {
	db := d.getDB(tx...)
	order := field + " ASC, id ASC"
	if orderDir == orderDirDesc {
		order = field + " DESC, id DESC"
	}

	if domain != "" {
		db = db.Where("domain = ?", domain)
	}

	var sipScores []*SipScoreModel
	err := db.Order(order).Limit(int(limit)).Find(&sipScores).Error

	return sipScores, err
}

func (d *Dao) listSipScoreByUintFieldWithCursor(domain string, field string, orderDir string, lastID uint32, lastValue uint32, limit uint32, tx ...*gorm.DB) ([]*SipScoreModel, error) {
	db := d.getDB(tx...)
	whereOp := ">"
	idOp := ">"
	order := field + " ASC, updated_at ASC, id ASC"
	if orderDir == orderDirDesc {
		whereOp = "<"
		idOp = "<"
		order = field + " DESC, updated_at DESC, id DESC"
	}

	if domain != "" {
		db = db.Where("domain = ?", domain)
	}

	var sipScores []*SipScoreModel
	err := db.Where(field+" "+whereOp+" ? OR ("+field+" = ? AND id "+idOp+" ?)", lastValue, lastValue, lastID).
		Order(order).Limit(int(limit)).Find(&sipScores).Error

	return sipScores, err
}

func (d *Dao) listSipScoreByUintField(domain string, field string, orderDir string, limit uint32, tx ...*gorm.DB) ([]*SipScoreModel, error) {
	db := d.getDB(tx...)
	order := field + " ASC, updated_at ASC, id ASC"
	if orderDir == orderDirDesc {
		order = field + " DESC, updated_at DESC, id DESC"
	}

	if domain != "" {
		db = db.Where("domain = ?", domain)
	}

	var sipScores []*SipScoreModel
	err := db.Order(order).Limit(int(limit)).Find(&sipScores).Error

	return sipScores, err
}

// DecrSipScoreStats 多字段递减，减少 DB 操作
func (d *Dao) DecrSipScoreStats(sipScoreID uint32, entryCount uint32, participantCount uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	return db.Model(&SipScoreModel{}).
		Where("id = ?", sipScoreID).
		UpdateColumns(map[string]interface{}{
			"entry_count":       gorm.Expr("GREATEST(entry_count - ?, 0)", entryCount),
			"participant_count": gorm.Expr("GREATEST(participant_count - ?, 0)", participantCount),
		}).Error
}

type SipScoreEntryModel struct {
	ID             uint32 `gorm:"primarykey;index:idx_hottest,priority:3;index:idx_newest,priority:3;index:idx_score,priority:3"`
	CreatedAt      time.Time
	UpdatedAt      time.Time             `gorm:"index:idx_newest,priority:2"`
	DeletedAt      soft_delete.DeletedAt `gorm:"index;softDelete:nano"`
	SipScoreID     uint32                `gorm:"index:idx_hottest,priority:1;index:idx_newest,priority:1;index:idx_score,priority:1"`
	LastModifiedBy uint32
	CreatorID      uint32
	IsReport       bool

	// 冗余统计字段 - 用于排序
	ParticipantCount uint32 `gorm:"index:idx_hottest,priority:2"`
	CommentCount     uint32
	ScoreTotal       uint32
	ScoreAvg         uint32 `gorm:"index:idx_score,priority:2"` // 实际是 ScoreAvg * 100 保留两位小数

	// 用户可编辑字段
	Name        string `gorm:"index:idx_ft_entry_search,class:FULLTEXT,option:WITH PARSER ngram,priority:1;type:varchar(100);not null"`
	Description string `gorm:"index:idx_ft_entry_search,class:FULLTEXT,option:WITH PARSER ngram,priority:2;type:varchar(500)"`
	CoverImg    string `gorm:"type:varchar(255)"`
}

func (SipScoreEntryModel) TableName() string {
	return "sip_score_entries"
}

func (s *SipScoreEntryModel) Create() error {
	return dao.DB.Create(s).Error
}

func (s *SipScoreEntryModel) Save(tx ...*gorm.DB) error {
	db := dao.DB
	if len(tx) == 1 {
		db = tx[0]
	}

	return db.Save(s).Error
}

func (s *SipScoreEntryModel) Delete(tx *gorm.DB) error {
	return tx.Delete(s).Error
}

func (s *SipScoreEntryModel) Get(id uint32) error {
	return dao.DB.First(s, id).Error
}

func (s *SipScoreEntryModel) BeReported() error {
	s.IsReport = true
	return s.Save()
}

func (d *Dao) GetSipScoreEntry(sipScoreID, entryID uint32, tx ...*gorm.DB) (*SipScoreEntryModel, error) {
	db := d.getDB(tx...)
	var entry SipScoreEntryModel
	err := db.Where("id = ? AND sip_score_id = ?", entryID, sipScoreID).First(&entry).Error
	return &entry, err
}

func (d *Dao) LockSipScoreEntryForUpdate(sipScoreID, entryID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	var entry SipScoreEntryModel
	result := db.Model(&SipScoreEntryModel{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id").
		Where("id = ? AND sip_score_id = ?", entryID, sipScoreID).
		Take(&entry)
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (d *Dao) BatchCreateSipScoreEntries(entries []*SipScoreEntryModel, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	return db.Create(entries).Error
}

func (d *Dao) IncrSipScoreEntryScore(sipScoreID, entryID uint32, scoreIncr uint32, participantIncr uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryModel{}).
		Where("id = ? AND sip_score_id = ?", entryID, sipScoreID).
		UpdateColumns(map[string]interface{}{
			"score_total":       gorm.Expr("score_total + ?", scoreIncr),
			"participant_count": gorm.Expr("participant_count + ?", participantIncr),
		})
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	if result.Error != nil {
		return result.Error
	}
	return d.refreshSipScoreEntryScoreAvg(sipScoreID, entryID, tx...)
}

func (d *Dao) UpdateSipScoreEntry(sipScoreID, entryID uint32, update map[string]interface{}, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	result := db.Model(&SipScoreEntryModel{}).Where("id = ? AND sip_score_id = ?", entryID, sipScoreID).Updates(update)
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// GetSipScoreEntryIDs 用于筛选 未被删除的 entryID
func (d *Dao) GetSipScoreEntryIDs(sipScoreID uint32, entryIDs []uint32, tx ...*gorm.DB) ([]uint32, error) {
	db := d.getDB(tx...)

	var result []uint32
	err := db.Model(&SipScoreEntryModel{}).
		Where("sip_score_id = ? AND id IN ?", sipScoreID, entryIDs).
		Pluck("id", &result).Error

	return result, err
}

func (d *Dao) DeleteSipScoreEntries(sipScoreID uint32, entryIDs []uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	return db.Where("sip_score_id = ? AND id IN ?", sipScoreID, entryIDs).Delete(&SipScoreEntryModel{}).Error
}

func (d *Dao) GetSipScoreEntryStats(sipScoreID uint32, entryIDs []uint32, tx ...*gorm.DB) (entryCount uint32, participantCount uint32, err error) {
	db := d.getDB(tx...)

	type result struct {
		EntryCount       uint32
		ParticipantCount uint32
	}

	var r result

	err = db.Model(&SipScoreEntryModel{}).
		Select("COUNT(*) as entry_count, COALESCE(SUM(participant_count),0) as participant_count").
		Where("sip_score_id = ? AND id IN ?", sipScoreID, entryIDs).Scan(&r).Error

	if err != nil {
		return
	}

	return r.EntryCount, r.ParticipantCount, nil
}

func (d *Dao) ListSipScoreEntriesNewest(sipScoreID, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	return d.listSipScoreEntriesByTimeField(sipScoreID, "updated_at", orderDirDesc, limit, tx...)
}

func (d *Dao) SearchSipScoreEntry(sipScoreID uint32, keyword string, limit uint32) ([]*SipScoreEntryModel, error) {
	var entries []*SipScoreEntryModel
	err := d.DB.
		Where("sip_score_id = ?", sipScoreID).
		Where("MATCH(name, description) AGAINST(? IN BOOLEAN MODE)", keyword).
		Where("deleted_at = 0").
		Order("created_at DESC, id DESC").
		Limit(int(limit)).
		Find(&entries).Error
	return entries, err
}

func (d *Dao) SearchSipScoreEntryWithCursor(sipScoreID uint32, keyword string, lastID uint32, lastCreatedAt time.Time, limit uint32) ([]*SipScoreEntryModel, error) {
	var entries []*SipScoreEntryModel
	err := d.DB.
		Where("sip_score_id = ?", sipScoreID).
		Where("MATCH(name, description) AGAINST(? IN BOOLEAN MODE)", keyword).
		Where("deleted_at = 0").
		Where("(created_at, id) < (?, ?)", lastCreatedAt, lastID).
		Order("created_at DESC, id DESC").
		Limit(int(limit)).
		Find(&entries).Error
	return entries, err
}

func (d *Dao) ListSipScoreEntriesNewestWithCursor(sipScoreID, lastID uint32, lastUpdatedAt time.Time, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	return d.listSipScoreEntriesByTimeFieldWithCursor(sipScoreID, "updated_at", "DESC", lastID, lastUpdatedAt, limit, tx...)
}

// 热门
func (d *Dao) ListSipScoreEntriesHottest(sipScoreID, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	return d.listSipScoreEntriesByUintField(sipScoreID, "participant_count", "DESC", limit, tx...)
}

func (d *Dao) ListSipScoreEntriesHottestWithCursor(sipScoreID, lastID uint32, lastCount uint32, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	return d.listSipScoreEntriesByUintFieldWithCursor(sipScoreID, "participant_count", "DESC", lastID, lastCount, limit, tx...)
}

// 高分 / 低分
func (d *Dao) ListSipScoreEntriesHighestScore(sipScoreID, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	return d.listSipScoreEntriesByUintField(sipScoreID, "score_avg", "DESC", limit, tx...)
}

func (d *Dao) ListSipScoreEntriesHighestScoreWithCursor(sipScoreID, lastID uint32, lastScore uint32, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	return d.listSipScoreEntriesByUintFieldWithCursor(sipScoreID, "score_avg", "DESC", lastID, lastScore, limit, tx...)
}

func (d *Dao) ListSipScoreEntriesLowestScore(sipScoreID, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	return d.listSipScoreEntriesByUintField(sipScoreID, "score_avg", "ASC", limit, tx...)
}

func (d *Dao) ListSipScoreEntriesLowestScoreWithCursor(sipScoreID, lastID uint32, lastScore uint32, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	return d.listSipScoreEntriesByUintFieldWithCursor(sipScoreID, "score_avg", "ASC", lastID, lastScore, limit, tx...)
}

// listSipScoreEntriesByTimeFieldWithCursor
// field: e.g. "updated_at", "created_at"
// orderDir: "ASC" or "DESC"
// 按时间字段排序的通用函数，支持 cursor 分页
func (d *Dao) listSipScoreEntriesByTimeFieldWithCursor(sipScoreID uint32, field string, orderDir string, lastID uint32, lastTime time.Time, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	db := d.getDB(tx...)

	whereOp := ">"
	idOp := ">"
	order := field + " ASC, id ASC"
	if orderDir == orderDirDesc {
		whereOp = "<"
		idOp = "<"
		order = field + " DESC, id DESC"
	}

	// e.g. sip_score_id = ? AND (updated_at < ? OR (updated_at = ? AND id < ?))
	var entries []*SipScoreEntryModel
	err := db.Where("sip_score_id = ? AND ("+field+" "+whereOp+" ? OR ("+field+" = ? AND id "+idOp+" ?))",
		sipScoreID, lastTime, lastTime, lastID,
	).Order(order).Limit(int(limit)).Find(&entries).Error

	return entries, err
}

// listSipScoreEntriesByTimeField
// field: 同上
// orderDir: 同上
// 按时间字段排序的通用函数，适用于第一页请求（没有 cursor）
func (d *Dao) listSipScoreEntriesByTimeField(sipScoreID uint32, field string, orderDir string, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	db := d.getDB(tx...)
	order := field + " ASC, id ASC"
	if orderDir == orderDirDesc {
		order = field + " DESC, id DESC"
	}

	var entries []*SipScoreEntryModel
	err := db.Where("sip_score_id = ?", sipScoreID).
		Order(order).Limit(int(limit)).Find(&entries).Error

	return entries, err
}

// listSipScoreEntriesByUintFieldWithCursor
// field: e.g. "participant_count" or "score_avg"
// orderDir: "ASC" or "DESC"
// 按 uint 字段排序的通用函数，支持 cursor 分页
func (d *Dao) listSipScoreEntriesByUintFieldWithCursor(sipScoreID uint32, field string, orderDir string, lastID uint32, lastValue uint32, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	db := d.getDB(tx...)

	whereOp := ">"
	idOp := ">"
	order := field + " ASC, id ASC"
	if orderDir == orderDirDesc {
		whereOp = "<"
		idOp = "<"
		order = field + " DESC, id DESC"
	}

	var entries []*SipScoreEntryModel
	err := db.
		Where("sip_score_id = ? AND ("+field+" "+whereOp+" ? OR ("+field+" = ? AND id "+idOp+" ?))",
			sipScoreID, lastValue, lastValue, lastID,
		).
		Order(order).Limit(int(limit)).Find(&entries).Error

	return entries, err
}

// listSipScoreEntriesByUintField
// field: e.g. 同上
// orderDir: 同上
// 按 uint 字段排序的通用函数，适用于第一页请求（没有 cursor）
func (d *Dao) listSipScoreEntriesByUintField(sipScoreID uint32, field string, orderDir string, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryModel, error) {
	db := d.getDB(tx...)
	order := field + " ASC, id ASC"
	if orderDir == orderDirDesc {
		order = field + " DESC, id DESC"
	}

	var entries []*SipScoreEntryModel
	err := db.
		Where("sip_score_id = ?", sipScoreID).
		Order(order).Limit(int(limit)).Find(&entries).Error

	return entries, err
}

// BatchListSipScoreEntriesHottest 批量获取多个榜单的热门条目，返回结果按榜单 ID 分组
// 不如窗口函数
func (d *Dao) BatchListSipScoreEntriesHottest(sipScoreIDs []uint32, limit uint32, tx ...*gorm.DB) (map[uint32][]*SipScoreEntryModel, error) {
	if len(sipScoreIDs) == 0 {
		return map[uint32][]*SipScoreEntryModel{}, nil
	}

	db := d.getDB(tx...)

	var entries []*SipScoreEntryModel

	// 按热门排序查全部
	err := db.
		Where("sip_score_id IN ?", sipScoreIDs).
		Order("sip_score_id ASC, participant_count DESC, updated_at DESC, id DESC").
		Find(&entries).Error

	if err != nil {
		return nil, err
	}

	// 分组并截断
	result := make(map[uint32][]*SipScoreEntryModel)

	for _, e := range entries {
		list := result[e.SipScoreID]
		if uint32(len(list)) >= limit {
			continue
		}
		result[e.SipScoreID] = append(list, e)
	}

	return result, nil
}

//// BatchListSipScoreEntriesHottest 批量获取多个 sipScoreID 的热门条目，返回结果按 sipScoreID 分组
//// 学习 SQL 语句是对的（虽然我数据库作业也是抄的）
//// 虽然因为 mysql-5.7 不支持，但保留给予提示——sql语句🐮
//func (d *Dao) BatchListSipScoreEntriesHottest(sipScoreIDs []uint32, limit uint32, tx ...*gorm.DB) (map[uint32][]*SipScoreEntryModel, error) {
//	if len(sipScoreIDs) == 0 {
//		return map[uint32][]*SipScoreEntryModel{}, nil
//	}
//
//	db := d.getDB(tx...)
//
//	var entries []*SipScoreEntryModel
//
//	err := db.Raw(`
//		SELECT * FROM (
//			SELECT *,
//			       ROW_NUMBER() OVER (
//			           PARTITION BY sip_score_id
//			           ORDER BY participant_count DESC, id DESC
//			       ) AS rn
//			FROM sip_score_entry_models
//			WHERE sip_score_id IN ?
//		) t
//		WHERE t.rn <= ?
//	`, sipScoreIDs, limit).Scan(&entries).Error
//
//	if err != nil {
//		return nil, err
//	}
//
//	// 转换成 map
//	result := make(map[uint32][]*SipScoreEntryModel)
//	for _, e := range entries {
//		result[e.SipScoreID] = append(result[e.SipScoreID], e)
//	}
//
//	return result, nil
//}

type SipScoreEntryCommentRating struct {
	ID        uint32    `gorm:"primarykey;index:idx_newest,priority:4;index:idx_hottest,priority:4"`
	CreatedAt time.Time `gorm:"index:idx_newest,priority:3"`
	UpdatedAt time.Time
	DeletedAt soft_delete.DeletedAt `gorm:"index;softDelete:nano"`

	CreatorID      uint32 `gorm:"index:idx_user,priority:3"`
	LastModifiedBy uint32
	SipScoreID     uint32 `gorm:"index:idx_newest,priority:1;index:idx_hottest,priority:1;index:idx_user,priority:1"`
	EntryID        uint32 `gorm:"index:idx_newest,priority:2;index:idx_hottest,priority:2;index:idx_user,priority:2"`
	Rating         uint32 `gorm:"type:tinyint unsigned;not null"`
	Content        string `gorm:"type:varchar(2000);not null"`
	ImgURL         string `gorm:"type:varchar(255)"`

	LikeNum    uint32 `gorm:"index:idx_hottest,priority:3"`
	CommentNum uint32
}

func (SipScoreEntryCommentRating) TableName() string {
	return "sip_score_entry_comment_ratings"
}

func (d *Dao) CreateSipScoreEntryCommentRating(rating *SipScoreEntryCommentRating, tx ...*gorm.DB) (uint32, error) {
	db := d.getDB(tx...)
	err := db.Create(rating).Error
	return rating.ID, err
}

func (d *Dao) GetSipScoreEntryCommentRating(sipScoreID, entryID, ratingID uint32, tx ...*gorm.DB) (*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)

	var rating SipScoreEntryCommentRating
	err := db.Where("id = ? AND sip_score_id = ? AND entry_id = ?", ratingID, sipScoreID, entryID).First(&rating).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rating, err
}

func (d *Dao) GetSipScoreEntryCommentRatingForUpdate(sipScoreID, entryID, ratingID uint32, tx ...*gorm.DB) (*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)

	var rating SipScoreEntryCommentRating
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND sip_score_id = ? AND entry_id = ?", ratingID, sipScoreID, entryID).
		First(&rating).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rating, err
}

// GetSipScoreEntryCommentRatingByID 仅通过 rating ID 获取评分（用于通用评论创建等场景）
func (d *Dao) GetSipScoreEntryCommentRatingByID(ratingID uint32, tx ...*gorm.DB) (*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)

	var rating SipScoreEntryCommentRating
	err := db.Where("id = ? AND deleted_at = 0", ratingID).First(&rating).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rating, err
}

func (d *Dao) GetSipScoreEntryCommentRatingByUser(sipScoreID, entryID, userID uint32, tx ...*gorm.DB) (*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)

	var rating SipScoreEntryCommentRating
	err := db.Where("sip_score_id = ? AND entry_id = ? AND creator_id = ?", sipScoreID, entryID, userID).First(&rating).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rating, err
}

func (d *Dao) GetSipScoreEntryCommentRatingByUserForUpdate(sipScoreID, entryID, userID uint32, tx ...*gorm.DB) (*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)

	var rating SipScoreEntryCommentRating
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("sip_score_id = ? AND entry_id = ? AND creator_id = ?", sipScoreID, entryID, userID).
		First(&rating).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rating, err
}

func (d *Dao) ListSipScoreEntryCommentRatings(sipScoreID, entryID, offset, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)

	var ratings []*SipScoreEntryCommentRating
	err := db.Where("sip_score_id = ? AND entry_id = ?", sipScoreID, entryID).
		Offset(int(offset)).
		Order("id DESC").
		Limit(int(limit)).
		Find(&ratings).Error

	return ratings, err
}

func (d *Dao) ListSipScoreEntryCommentRatingsNewest(sipScoreID, entryID, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	return d.listSipScoreEntryCommentRatingsByTimeField(sipScoreID, entryID, "created_at", "DESC", limit, tx...)
}

func (d *Dao) ListSipScoreEntryCommentRatingsNewestWithCursor(sipScoreID, entryID, lastID uint32, lastCreatedAt time.Time, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	return d.listSipScoreEntryCommentRatingsByTimeFieldWithCursor(sipScoreID, entryID, "created_at", "DESC", lastID, lastCreatedAt, limit, tx...)
}

func (d *Dao) ListSipScoreEntryCommentRatingsHottest(sipScoreID, entryID, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	return d.listSipScoreEntryCommentRatingsByUintField(sipScoreID, entryID, "like_num", "DESC", limit, tx...)
}

func (d *Dao) ListSipScoreEntryCommentRatingsHottestWithCursor(sipScoreID, entryID, lastID uint32, lastLikeNum uint32, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	return d.listSipScoreEntryCommentRatingsByUintFieldWithCursor(sipScoreID, entryID, "like_num", "DESC", lastID, lastLikeNum, limit, tx...)
}

func (d *Dao) listSipScoreEntryCommentRatingsByTimeField(sipScoreID, entryID uint32, field string, orderDir string, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)
	order := field + " ASC, id ASC"
	if orderDir == "DESC" {
		order = field + " DESC, id DESC"
	}

	var ratings []*SipScoreEntryCommentRating
	err := db.Where("sip_score_id = ? AND entry_id = ?", sipScoreID, entryID).
		Order(order).Limit(int(limit)).Find(&ratings).Error
	return ratings, err
}

func (d *Dao) listSipScoreEntryCommentRatingsByTimeFieldWithCursor(sipScoreID, entryID uint32, field string, orderDir string, lastID uint32, lastTime time.Time, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)

	whereOp := ">"
	idOp := ">"
	order := field + " ASC, id ASC"
	if orderDir == "DESC" {
		whereOp = "<"
		idOp = "<"
		order = field + " DESC, id DESC"
	}

	var ratings []*SipScoreEntryCommentRating
	err := db.Where("sip_score_id = ? AND entry_id = ? AND ("+field+" "+whereOp+" ? OR ("+field+" = ? AND id "+idOp+" ?))",
		sipScoreID, entryID, lastTime, lastTime, lastID,
	).Order(order).Limit(int(limit)).Find(&ratings).Error
	return ratings, err
}

func (d *Dao) listSipScoreEntryCommentRatingsByUintField(sipScoreID, entryID uint32, field string, orderDir string, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)
	order := field + " ASC, id ASC"
	if orderDir == "DESC" {
		order = field + " DESC, id DESC"
	}

	var ratings []*SipScoreEntryCommentRating
	err := db.Where("sip_score_id = ? AND entry_id = ?", sipScoreID, entryID).
		Order(order).Limit(int(limit)).Find(&ratings).Error
	return ratings, err
}

func (d *Dao) listSipScoreEntryCommentRatingsByUintFieldWithCursor(sipScoreID, entryID uint32, field string, orderDir string, lastID uint32, lastValue uint32, limit uint32, tx ...*gorm.DB) ([]*SipScoreEntryCommentRating, error) {
	db := d.getDB(tx...)

	whereOp := ">"
	idOp := ">"
	order := field + " ASC, id ASC"
	if orderDir == "DESC" {
		whereOp = "<"
		idOp = "<"
		order = field + " DESC, id DESC"
	}

	var ratings []*SipScoreEntryCommentRating
	err := db.Where("sip_score_id = ? AND entry_id = ? AND ("+field+" "+whereOp+" ? OR ("+field+" = ? AND id "+idOp+" ?))",
		sipScoreID, entryID, lastValue, lastValue, lastID,
	).Order(order).Limit(int(limit)).Find(&ratings).Error
	return ratings, err
}

func (d *Dao) UpdateSipScoreEntryScoreByRatingDelta(sipScoreID, entryID uint32, delta int, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryModel{}).
		Where("id = ? AND sip_score_id = ?", entryID, sipScoreID).
		UpdateColumns(map[string]interface{}{
			"score_total": gorm.Expr("GREATEST(CAST(score_total AS SIGNED) + ?, 0)", delta),
		})
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	if result.Error != nil {
		return result.Error
	}
	return d.refreshSipScoreEntryScoreAvg(sipScoreID, entryID, tx...)
}

func (d *Dao) DecrSipScoreEntryScore(sipScoreID, entryID uint32, rating uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryModel{}).
		Where("id = ? AND sip_score_id = ?", entryID, sipScoreID).
		UpdateColumns(map[string]interface{}{
			"score_total":       gorm.Expr("GREATEST(CAST(score_total AS SIGNED) - ?, 0)", rating),
			"participant_count": gorm.Expr("GREATEST(participant_count - 1, 0)"),
		})
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	if result.Error != nil {
		return result.Error
	}
	return d.refreshSipScoreEntryScoreAvg(sipScoreID, entryID, tx...)
}

func (d *Dao) refreshSipScoreEntryScoreAvg(sipScoreID, entryID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	return db.Model(&SipScoreEntryModel{}).
		Where("id = ? AND sip_score_id = ?", entryID, sipScoreID).
		UpdateColumn(
			"score_avg",
			gorm.Expr("CASE WHEN participant_count = 0 THEN 0 ELSE (score_total * 100) / participant_count END"),
		).Error
}

// IncrSipScoreEntryCommentRatingCommentNum 原子递增评分的评论数
func (d *Dao) IncrSipScoreEntryCommentRatingCommentNum(sipScoreID, entryID, ratingID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryCommentRating{}).
		Where("id = ? AND sip_score_id = ? AND entry_id = ? AND deleted_at = 0", ratingID, sipScoreID, entryID).
		UpdateColumn("comment_num", gorm.Expr("comment_num + 1"))
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// DecrSipScoreEntryCommentRatingCommentNum 原子递减评分的评论数
func (d *Dao) DecrSipScoreEntryCommentRatingCommentNum(sipScoreID, entryID, ratingID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryCommentRating{}).
		Where("id = ? AND sip_score_id = ? AND entry_id = ? AND deleted_at = 0 AND comment_num > 0", ratingID, sipScoreID, entryID).
		UpdateColumn("comment_num", gorm.Expr("comment_num - 1"))
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (d *Dao) UpdateSipScoreEntryCommentRating(sipScoreID, entryID, ratingID uint32, update map[string]interface{}, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryCommentRating{}).
		Where("id = ? AND sip_score_id = ? AND entry_id = ?", ratingID, sipScoreID, entryID).
		Updates(update)
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// IncrSipScoreEntryCommentRatingLikeNum 原子递增评分的点赞数
func (d *Dao) IncrSipScoreEntryCommentRatingLikeNum(sipScoreID, entryID, ratingID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryCommentRating{}).
		Where("id = ? AND sip_score_id = ? AND entry_id = ? AND deleted_at = 0", ratingID, sipScoreID, entryID).
		UpdateColumn("like_num", gorm.Expr("like_num + 1"))
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// DecrSipScoreEntryCommentRatingLikeNum 原子递减评分的点赞数
func (d *Dao) DecrSipScoreEntryCommentRatingLikeNum(sipScoreID, entryID, ratingID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryCommentRating{}).
		Where("id = ? AND sip_score_id = ? AND entry_id = ? AND deleted_at = 0 AND like_num > 0", ratingID, sipScoreID, entryID).
		UpdateColumn("like_num", gorm.Expr("like_num - 1"))
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// IncrSipScoreEntryCommentCount 原子递增 Entry 的评论数
func (d *Dao) IncrSipScoreEntryCommentCount(sipScoreID, entryID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryModel{}).
		Where("id = ? AND sip_score_id = ?", entryID, sipScoreID).
		UpdateColumn("comment_count", gorm.Expr("comment_count + 1"))
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// DecrSipScoreEntryCommentCount 原子递减 Entry 的评论数
func (d *Dao) DecrSipScoreEntryCommentCount(sipScoreID, entryID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)

	result := db.Model(&SipScoreEntryModel{}).
		Where("id = ? AND sip_score_id = ? AND comment_count > 0", entryID, sipScoreID).
		UpdateColumn("comment_count", gorm.Expr("comment_count - 1"))
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (d *Dao) DeleteSipScoreEntryCommentRating(sipScoreID, entryID, ratingID uint32, tx ...*gorm.DB) error {
	db := d.getDB(tx...)
	result := db.Where("id = ? AND sip_score_id = ? AND entry_id = ?", ratingID, sipScoreID, entryID).
		Delete(&SipScoreEntryCommentRating{})
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}
