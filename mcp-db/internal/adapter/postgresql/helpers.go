package postgresql

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
	"github.com/jackc/pgx/v5"
)

const defaultLimit = 100
const maxLimit = 200

func argString(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	switch value := args[key].(type) {
	case string:
		return strings.TrimSpace(value)
	case []byte:
		return strings.TrimSpace(string(value))
	default:
		return ""
	}
}

func requiredString(args map[string]any, key string) (string, error) {
	value := argString(args, key)
	if value == "" {
		return "", entity.Error("invalid_input", "The "+key+" argument is required.")
	}
	return value, nil
}

func optionalString(args map[string]any, key string) any {
	value := argString(args, key)
	if value == "" {
		return nil
	}
	return value
}

func argInt(args map[string]any, key string, fallback int) int {
	if args == nil {
		return fallback
	}
	switch value := args[key].(type) {
	case int:
		return value
	case int32:
		return int(value)
	case int64:
		return int(value)
	case float64:
		return int(value)
	case json.Number:
		if parsed, err := value.Int64(); err == nil {
			return int(parsed)
		}
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			return parsed
		}
	}
	return fallback
}

func requiredInt(args map[string]any, key string) (int, error) {
	if args == nil {
		return 0, entity.Error("invalid_input", "The "+key+" argument is required.")
	}
	if _, ok := args[key]; !ok {
		return 0, entity.Error("invalid_input", "The "+key+" argument is required.")
	}
	value := argInt(args, key, 0)
	if value == 0 {
		return 0, entity.Error("invalid_input", "The "+key+" argument is invalid.")
	}
	return value, nil
}

func optionalInt(args map[string]any, key string) any {
	if args == nil {
		return nil
	}
	if _, ok := args[key]; !ok {
		return nil
	}
	value := argInt(args, key, 0)
	if value == 0 {
		return nil
	}
	return value
}

func argBool(args map[string]any, key string, fallback bool) bool {
	if args == nil {
		return fallback
	}
	switch value := args[key].(type) {
	case bool:
		return value
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func enum(args map[string]any, key string, fallback string, allowed ...string) (string, error) {
	value := argString(args, key)
	if value == "" {
		return fallback, nil
	}
	for _, item := range allowed {
		if strings.EqualFold(value, item) {
			return strings.ToLower(value), nil
		}
	}
	return "", entity.Error("invalid_input", "The "+key+" argument is invalid.")
}

func payloadString(args map[string]any, key string, required bool) (any, error) {
	if args == nil {
		if required {
			return nil, entity.Error("invalid_input", "The "+key+" argument is required.")
		}
		return nil, nil
	}
	value, ok := args[key]
	if !ok || value == nil {
		if required {
			return nil, entity.Error("invalid_input", "The "+key+" argument is required.")
		}
		return nil, nil
	}
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			if required {
				return nil, entity.Error("invalid_input", "The "+key+" argument is required.")
			}
			return nil, nil
		}
		if json.Valid([]byte(typed)) {
			return typed, nil
		}
		return nil, entity.Error("invalid_input", "The "+key+" argument must be valid JSON.")
	case map[string]any, []any:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return nil, entity.Error("invalid_input", "The "+key+" argument could not be encoded.")
		}
		return string(encoded), nil
	default:
		return nil, entity.Error("invalid_input", "The "+key+" argument must be an object or JSON string.")
	}
}

func page(args map[string]any) (int, int, error) {
	limit := argInt(args, "limit", defaultLimit)
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	offset := 0
	if cursor := argString(args, "cursor"); cursor != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return 0, 0, entity.Error("invalid_input", "The cursor argument is invalid.")
		}
		offset, err = strconv.Atoi(string(decoded))
		if err != nil || offset < 0 {
			return 0, 0, entity.Error("invalid_input", "The cursor argument is invalid.")
		}
	}
	return limit, offset, nil
}

func nextCursor(offset, limit, returned int) any {
	if returned < limit {
		return nil
	}
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset + limit)))
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (s *Store) queryOne(ctx context.Context, sql string, args ...any) (map[string]any, error) {
	return queryOneFrom(ctx, s.pool, sql, args...)
}

func queryOneFrom(ctx context.Context, q queryer, sql string, args ...any) (map[string]any, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, entity.ErrUnavailable
		}
		return nil, entity.ErrNotFound
	}
	row, err := collectRow(rows)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	return row, nil
}

func (s *Store) queryList(ctx context.Context, sql string, limit, offset int, args ...any) (map[string]any, error) {
	queryArgs := append(append([]any{}, args...), limit+1, offset)
	rows, err := s.pool.Query(ctx, sql, queryArgs...)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		row, err := collectRow(rows)
		if err != nil {
			return nil, entity.ErrUnavailable
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, entity.ErrUnavailable
	}
	result := map[string]any{"items": items}
	if len(items) > limit {
		result["items"] = items[:limit]
		result["next_cursor"] = nextCursor(offset, limit, limit)
	}
	return result, nil
}

func (s *Store) execVoid(ctx context.Context, sql string, args ...any) (map[string]any, error) {
	tag, err := s.pool.Exec(ctx, sql, args...)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	if tag.RowsAffected() == 0 {
		return nil, entity.ErrNotFound
	}
	return map[string]any{"updated": true}, nil
}

func collectRow(rows pgx.Rows) (map[string]any, error) {
	fields := rows.FieldDescriptions()
	values, err := rows.Values()
	if err != nil {
		return nil, err
	}
	row := make(map[string]any, len(fields))
	for index, field := range fields {
		if index >= len(values) {
			break
		}
		row[string(field.Name)] = normalizeValue(values[index])
	}
	return row, nil
}

func normalizeValue(value any) any {
	switch typed := value.(type) {
	case nil, bool, int, int32, int64, float32, float64, string:
		return typed
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format(time.RFC3339Nano)
	case fmt.Stringer:
		return typed.String()
	default:
		return fmt.Sprint(typed)
	}
}

func (s *Store) require(ctx context.Context, existsSQL, ownedSQL string, args ...any) error {
	var exists bool
	if err := s.pool.QueryRow(ctx, existsSQL, args...).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.ErrNotFound
		}
		return entity.ErrUnavailable
	}
	if !exists {
		return entity.ErrNotFound
	}
	var owned bool
	if err := s.pool.QueryRow(ctx, ownedSQL, args...).Scan(&owned); err != nil {
		return entity.ErrUnavailable
	}
	if !owned {
		return entity.ErrForbidden
	}
	return nil
}

func (s *Store) requireSeries(ctx context.Context, userID, seriesID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM series WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM series WHERE id = $1 AND user_id = $2)`,
		seriesID, userID)
}

func (s *Store) requireEpisode(ctx context.Context, userID, episodeID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM episodes WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM episodes e JOIN series s ON s.id = e.series_id
		 WHERE e.id = $1 AND s.user_id = $2)`, episodeID, userID)
}

func (s *Store) requireCharacter(ctx context.Context, userID, characterID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM characters WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM characters WHERE id = $1 AND user_id = $2)`,
		characterID, userID)
}

func (s *Store) requireStory(ctx context.Context, userID, storyID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM stories WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM stories st
		 JOIN episodes e ON e.id = st.episode_id
		 JOIN series s ON s.id = e.series_id
		 WHERE st.id = $1 AND s.user_id = $2)`, storyID, userID)
}

func (s *Store) requireVersion(ctx context.Context, userID, versionID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM character_versions WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM character_versions v JOIN characters c ON c.id = v.character_id
		 WHERE v.id = $1 AND c.user_id = $2)`, versionID, userID)
}

func (s *Store) requireRun(ctx context.Context, userID, runID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM workflow_runs WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM workflow_runs WHERE id = $1 AND user_id = $2)`,
		runID, userID)
}

func (s *Store) requireTask(ctx context.Context, userID, taskID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM workflow_tasks WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM workflow_tasks t JOIN workflow_runs r ON r.id = t.run_id
		 WHERE t.id = $1 AND r.user_id = $2)`, taskID, userID)
}

func (s *Store) requireImage(ctx context.Context, userID, imageID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM character_images WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM character_images i JOIN characters c ON c.id = i.character_id
		 WHERE i.id = $1 AND c.user_id = $2)`, imageID, userID)
}

func (s *Store) requireCanonFact(ctx context.Context, userID, factID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM canon_facts WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM canon_facts f JOIN series s ON s.id = f.series_id
		 WHERE f.id = $1 AND s.user_id = $2)`, factID, userID)
}

func (s *Store) requireCheck(ctx context.Context, userID, checkID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM continuity_checks WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM continuity_checks ch JOIN series s ON s.id = ch.series_id
		 WHERE ch.id = $1 AND s.user_id = $2)`, checkID, userID)
}

func (s *Store) requireConflict(ctx context.Context, userID, conflictID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM continuity_conflicts WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM continuity_conflicts cf
		 JOIN continuity_checks ch ON ch.id = cf.check_id
		 JOIN series s ON s.id = ch.series_id
		 WHERE cf.id = $1 AND s.user_id = $2)`, conflictID, userID)
}

func (s *Store) requireEditRequest(ctx context.Context, userID, requestID string, story bool) error {
	if story {
		return s.require(ctx,
			`SELECT EXISTS (SELECT 1 FROM story_edit_requests WHERE id = $1)`,
			`SELECT EXISTS (SELECT 1 FROM story_edit_requests q
			 JOIN stories st ON st.id = q.story_id
			 JOIN episodes e ON e.id = st.episode_id
			 JOIN series s ON s.id = e.series_id
			 WHERE q.id = $1 AND s.user_id = $2)`, requestID, userID)
	}
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM character_edit_requests WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM character_edit_requests q JOIN characters c ON c.id = q.character_id
		 WHERE q.id = $1 AND c.user_id = $2)`, requestID, userID)
}

func (s *Store) requireTitle(ctx context.Context, userID, titleID string) error {
	return s.require(ctx,
		`SELECT EXISTS (SELECT 1 FROM titles WHERE id = $1)`,
		`SELECT EXISTS (SELECT 1 FROM titles t JOIN stories st ON st.id = t.story_id
		 JOIN episodes e ON e.id = st.episode_id JOIN series s ON s.id = e.series_id
		 WHERE t.id = $1 AND s.user_id = $2)`, titleID, userID)
}
