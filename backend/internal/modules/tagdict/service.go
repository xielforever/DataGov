// Package tagdict 提供 Drift 标签受控词表（键 + 每键可选值）的 CRUD。
//
// drift_instances.tags 仍是开放 jsonb，本词表是「建议域」：约束 UI 可选标签键值，
// 不在 DB 层硬约束实例标签。照 system.NewService(db) 单参构造，无 vault/drift 依赖。
//
// 两层结构（照 CodeManage 的 code_sets + code_values 范式）：
//   - drift_tag_keys   = 标签键（env / region / cloud）
//   - drift_tag_values = 每键的可选值（env 键下 dev / prd / stg）
package tagdict

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound 表示词表条目（键或值）未找到（已删除或不存在）。
var ErrNotFound = errors.New("tag dictionary entry not found")

// TagKey 是标签键（如 env）。
type TagKey struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
}

// TagValue 是某键下的一个可选值（如 env 键下 dev）。
type TagValue struct {
	ID        string `json:"id"`
	KeyID     string `json:"keyId"`
	Value     string `json:"value"`
	Label     string `json:"label"`
	SortOrder int    `json:"sortOrder"`
}

// TagKeyWithValues 是聚合视图：一个键及其全部可选值。供前端标签输入器一次加载。
type TagKeyWithValues struct {
	TagKey
	Values []TagValue `json:"values"`
}

// CreateTagKeyRequest 新建标签键的请求体。
type CreateTagKeyRequest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
}

// UpdateTagKeyRequest 编辑标签键（ID 从路径取）。
type UpdateTagKeyRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
}

// CreateTagValueRequest 新建标签值的请求体。
type CreateTagValueRequest struct {
	Value     string `json:"value"`
	Label     string `json:"label"`
	SortOrder int    `json:"sortOrder"`
}

// UpdateTagValueRequest 编辑标签值（ID 从路径取）。
type UpdateTagValueRequest struct {
	Value     string `json:"value"`
	Label     string `json:"label"`
	SortOrder int    `json:"sortOrder"`
}

// Service 持有数据库连接，提供标签词表 CRUD。
type Service struct {
	db *pgxpool.Pool
}

// NewService 构造标签词表服务。
func NewService(db *pgxpool.Pool) *Service {
	return &Service{db: db}
}

// ListTagKeys 返回全部未删除的标签键，按 sort_order、id 排序。
func (service *Service) ListTagKeys(ctx context.Context) ([]TagKey, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, name, description, sort_order
		FROM drift_tag_keys
		WHERE deleted_at IS NULL
		ORDER BY sort_order, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TagKey, 0)
	for rows.Next() {
		var k TagKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Description, &k.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// ListTagDictionary 一次性返回所有键及其可选值（聚合），供前端标签输入器加载。
func (service *Service) ListTagDictionary(ctx context.Context) ([]TagKeyWithValues, error) {
	keys, err := service.ListTagKeys(ctx)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return []TagKeyWithValues{}, nil
	}
	// 一次查全部值，内存按 key 分组。
	rows, err := service.db.Query(ctx, `
		SELECT id, key_id, value, label, sort_order
		FROM drift_tag_values
		WHERE deleted_at IS NULL
		ORDER BY key_id, sort_order, value
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byKey := make(map[string][]TagValue)
	for rows.Next() {
		var v TagValue
		if err := rows.Scan(&v.ID, &v.KeyID, &v.Value, &v.Label, &v.SortOrder); err != nil {
			return nil, err
		}
		byKey[v.KeyID] = append(byKey[v.KeyID], v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]TagKeyWithValues, 0, len(keys))
	for _, k := range keys {
		vs := byKey[k.ID]
		if vs == nil {
			vs = []TagValue{}
		}
		out = append(out, TagKeyWithValues{TagKey: k, Values: vs})
	}
	return out, nil
}

// CreateTagKey 新建标签键。ID 即键名（如 env），冲突返回友好错误。
func (service *Service) CreateTagKey(ctx context.Context, req CreateTagKeyRequest) (TagKey, error) {
	if req.ID == "" || req.Name == "" {
		return TagKey{}, errors.New("id and name are required")
	}
	if _, err := service.db.Exec(ctx, `
		INSERT INTO drift_tag_keys (id, name, description, sort_order, updated_at)
		VALUES ($1, $2, $3, $4, now())
	`, req.ID, req.Name, req.Description, req.SortOrder); err != nil {
		if containsAny(err.Error(), "drift_tag_keys_pkey") {
			return TagKey{}, errors.New("标签键已存在")
		}
		return TagKey{}, err
	}
	return service.getTagKey(ctx, req.ID)
}

// UpdateTagKey 编辑标签键（不含 ID）。键不存在返回 ErrNotFound。
func (service *Service) UpdateTagKey(ctx context.Context, id string, req UpdateTagKeyRequest) (TagKey, error) {
	if req.Name == "" {
		return TagKey{}, errors.New("name is required")
	}
	tag, err := service.db.Exec(ctx, `
		UPDATE drift_tag_keys
		SET name = $2, description = $3, sort_order = $4, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id, req.Name, req.Description, req.SortOrder)
	if err != nil {
		return TagKey{}, err
	}
	if tag.RowsAffected() == 0 {
		return TagKey{}, ErrNotFound
	}
	return service.getTagKey(ctx, id)
}

// DeleteTagKey 软删除标签键（同时软删该键下全部值）。
func (service *Service) DeleteTagKey(ctx context.Context, id string) error {
	tx, err := service.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE drift_tag_keys SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	// 级联软删该键下的值。
	if _, err := tx.Exec(ctx, `
		UPDATE drift_tag_values SET deleted_at = now(), updated_at = now()
		WHERE key_id = $1 AND deleted_at IS NULL
	`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (service *Service) getTagKey(ctx context.Context, id string) (TagKey, error) {
	var k TagKey
	err := service.db.QueryRow(ctx, `
		SELECT id, name, description, sort_order
		FROM drift_tag_keys
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&k.ID, &k.Name, &k.Description, &k.SortOrder)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TagKey{}, ErrNotFound
		}
		return TagKey{}, err
	}
	return k, nil
}

// ListTagValues 返回指定键的全部可选值，按 sort_order、value 排序。
func (service *Service) ListTagValues(ctx context.Context, keyID string) ([]TagValue, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, key_id, value, label, sort_order
		FROM drift_tag_values
		WHERE key_id = $1 AND deleted_at IS NULL
		ORDER BY sort_order, value
	`, keyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TagValue, 0)
	for rows.Next() {
		var v TagValue
		if err := rows.Scan(&v.ID, &v.KeyID, &v.Value, &v.Label, &v.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// CreateTagValue 在指定键下新建一个可选值。
func (service *Service) CreateTagValue(ctx context.Context, keyID string, req CreateTagValueRequest) (TagValue, error) {
	if req.Value == "" {
		return TagValue{}, errors.New("value is required")
	}
	id := fmt.Sprintf("%s:%s", keyID, req.Value)
	if _, err := service.db.Exec(ctx, `
		INSERT INTO drift_tag_values (id, key_id, value, label, sort_order, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
	`, id, keyID, req.Value, req.Label, req.SortOrder); err != nil {
		if containsAny(err.Error(), "drift_tag_values_key_value_uk") {
			return TagValue{}, errors.New("该键下此值已存在")
		}
		if containsAny(err.Error(), "drift_tag_values_pkey") {
			return TagValue{}, errors.New("该值已存在")
		}
		return TagValue{}, err
	}
	return service.getTagValue(ctx, id)
}

// UpdateTagValue 编辑标签值。值不存在返回 ErrNotFound。
func (service *Service) UpdateTagValue(ctx context.Context, id string, req UpdateTagValueRequest) (TagValue, error) {
	if req.Value == "" {
		return TagValue{}, errors.New("value is required")
	}
	tag, err := service.db.Exec(ctx, `
		UPDATE drift_tag_values
		SET value = $2, label = $3, sort_order = $4, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id, req.Value, req.Label, req.SortOrder)
	if err != nil {
		return TagValue{}, err
	}
	if tag.RowsAffected() == 0 {
		return TagValue{}, ErrNotFound
	}
	return service.getTagValue(ctx, id)
}

// DeleteTagValue 软删除标签值。
func (service *Service) DeleteTagValue(ctx context.Context, id string) error {
	tag, err := service.db.Exec(ctx, `
		UPDATE drift_tag_values SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (service *Service) getTagValue(ctx context.Context, id string) (TagValue, error) {
	var v TagValue
	err := service.db.QueryRow(ctx, `
		SELECT id, key_id, value, label, sort_order
		FROM drift_tag_values
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&v.ID, &v.KeyID, &v.Value, &v.Label, &v.SortOrder)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TagValue{}, ErrNotFound
		}
		return TagValue{}, err
	}
	return v, nil
}

// containsAny 判断 s 是否包含任一子串（用于识别 PG 唯一约束/主键冲突错误）。
func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
