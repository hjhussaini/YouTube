package postgresql

import (
	"context"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

func (s *Store) createCharacter(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	name, err := requiredString(call.Args, "name")
	if err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "draft", "draft", "pending_confirmation")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO characters (user_id, name, role, description, status)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, user_id::text, name, role, description, status,
		          created_at, updated_at`,
		call.UserID, name, optionalString(call.Args, "role"),
		optionalString(call.Args, "description"), status)
}

func (s *Store) getCharacter(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	characterID := argString(call.Args, "character_id")
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT id::text, user_id::text, name, role, description, status, created_at, updated_at
		FROM characters WHERE id = $1 AND user_id = $2`, characterID, call.UserID)
}

func (s *Store) listCharacters(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT id::text, user_id::text, name, role, description, status, created_at, updated_at
		FROM characters WHERE user_id = $1
		ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`, limit, offset, call.UserID)
}

func (s *Store) updateCharacter(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	characterID := argString(call.Args, "character_id")
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		UPDATE characters SET
			name = COALESCE($3, name),
			role = COALESCE($4, role),
			description = COALESCE($5, description),
			updated_at = now()
		WHERE id = $1 AND user_id = $2
		RETURNING id::text, user_id::text, name, role, description, status,
		          created_at, updated_at`,
		characterID, call.UserID, optionalString(call.Args, "name"),
		optionalString(call.Args, "role"), optionalString(call.Args, "description"))
}

func (s *Store) setCharacterStatus(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	characterID := argString(call.Args, "character_id")
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "draft", "pending_confirmation", "approved", "archived")
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, entity.Error("invalid_input", "The status argument is required.")
	}
	return s.queryOne(ctx, `
		UPDATE characters SET status = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2
		RETURNING id::text, user_id::text, name, role, description, status,
		          created_at, updated_at`, characterID, call.UserID, status)
}

func (s *Store) createCharacterVersion(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	characterID := argString(call.Args, "character_id")
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "draft", "draft", "pending_confirmation")
	if err != nil {
		return nil, err
	}
	var version int
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM character_versions WHERE character_id = $1`,
		characterID).Scan(&version); err != nil {
		return nil, entity.ErrUnavailable
	}
	return s.queryOne(ctx, `
		INSERT INTO character_versions (character_id, version, summary, status)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, character_id::text, version, summary, status,
		          confirmed_by::text, confirmed_at, created_at, updated_at`,
		characterID, version, optionalString(call.Args, "summary"), status)
}

func (s *Store) getCharacterVersion(ctx context.Context, call entity.ToolCall, approvedOnly bool) (map[string]any, error) {
	versionID := argString(call.Args, "character_version_id")
	if err := s.requireVersion(ctx, call.UserID, versionID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT v.id::text, v.character_id::text, v.version, v.summary, v.status,
		       v.confirmed_by::text, v.confirmed_at, v.created_at, v.updated_at
		FROM character_versions v JOIN characters c ON c.id = v.character_id
		WHERE v.id = $1 AND c.user_id = $2
		  AND ($3::boolean = false OR v.status = 'approved')`, versionID, call.UserID, approvedOnly)
}

func (s *Store) listCharacterVersions(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	characterID := argString(call.Args, "character_id")
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT v.id::text, v.character_id::text, v.version, v.summary, v.status,
		       v.confirmed_by::text, v.confirmed_at, v.created_at, v.updated_at
		FROM character_versions v JOIN characters c ON c.id = v.character_id
		WHERE v.character_id = $1 AND c.user_id = $2
		ORDER BY v.version DESC LIMIT $3 OFFSET $4`, limit, offset, characterID, call.UserID)
}

func (s *Store) setCharacterVersionStatus(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	versionID := argString(call.Args, "character_version_id")
	if err := s.requireVersion(ctx, call.UserID, versionID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "draft", "pending_confirmation",
		"approved", "rejected", "archived")
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, entity.Error("invalid_input", "The status argument is required.")
	}
	var current string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM character_versions WHERE id = $1`, versionID).Scan(&current); err != nil {
		return nil, entity.ErrUnavailable
	}
	if current == entity.ConfirmationApproved && status != "archived" {
		return nil, entity.ErrForbidden
	}
	var confirmedBy any
	if status == "approved" {
		confirmedBy = call.UserID
	}
	return s.queryOne(ctx, `
		UPDATE character_versions SET
			status = $3,
			confirmed_by = COALESCE($4, confirmed_by),
			confirmed_at = CASE WHEN $4::text IS NULL THEN confirmed_at ELSE now() END,
			updated_at = now()
		WHERE id = $1
		RETURNING id::text, character_id::text, version, summary, status,
		          confirmed_by::text, confirmed_at, created_at, updated_at`,
		versionID, call.UserID, status, confirmedBy)
}

func (s *Store) upsertCharacterAttribute(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	versionID := argString(call.Args, "character_version_id")
	if err := s.requireVersion(ctx, call.UserID, versionID); err != nil {
		return nil, err
	}
	key, err := requiredString(call.Args, "attribute_key")
	if err != nil {
		return nil, err
	}
	value, err := requiredString(call.Args, "attribute_value")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO character_attributes (character_version_id, attribute_key, attribute_value)
		VALUES ($1, $2, $3)
		ON CONFLICT (character_version_id, attribute_key)
		DO UPDATE SET attribute_value = EXCLUDED.attribute_value
		RETURNING id::text, character_version_id::text, attribute_key, attribute_value, created_at`,
		versionID, key, value)
}

func (s *Store) listCharacterAttributes(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	versionID := argString(call.Args, "character_version_id")
	if err := s.requireVersion(ctx, call.UserID, versionID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT a.id::text, a.character_version_id::text, a.attribute_key,
		       a.attribute_value, a.created_at
		FROM character_attributes a JOIN character_versions v ON v.id = a.character_version_id
		JOIN characters c ON c.id = v.character_id
		WHERE a.character_version_id = $1 AND c.user_id = $2
		ORDER BY a.attribute_key ASC LIMIT $3 OFFSET $4`, limit, offset, versionID, call.UserID)
}

func (s *Store) deleteCharacterAttribute(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	versionID := argString(call.Args, "character_version_id")
	if err := s.requireVersion(ctx, call.UserID, versionID); err != nil {
		return nil, err
	}
	key, err := requiredString(call.Args, "attribute_key")
	if err != nil {
		return nil, err
	}
	return s.execVoid(ctx, `
		DELETE FROM character_attributes a USING character_versions v, characters c
		WHERE a.character_version_id = v.id AND v.id = $1 AND c.id = v.character_id
		  AND c.user_id = $2 AND a.attribute_key = $3`, versionID, call.UserID, key)
}

func (s *Store) upsertCharacterAccessory(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	versionID := argString(call.Args, "character_version_id")
	if err := s.requireVersion(ctx, call.UserID, versionID); err != nil {
		return nil, err
	}
	name, err := requiredString(call.Args, "name")
	if err != nil {
		return nil, err
	}
	category, err := enum(call.Args, "category", "other", "eyewear", "wristwear", "audio",
		"headwear", "jewelry", "bag", "weapon", "other")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO character_accessories
			(character_version_id, name, category, description, placement, is_signature)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (character_version_id, name) DO UPDATE SET
			category = EXCLUDED.category,
			description = EXCLUDED.description,
			placement = EXCLUDED.placement,
			is_signature = EXCLUDED.is_signature
		RETURNING id::text, character_version_id::text, name, category, description,
		          placement, is_signature, created_at`,
		versionID, name, category, optionalString(call.Args, "description"),
		optionalString(call.Args, "placement"), argBool(call.Args, "is_signature", false))
}

func (s *Store) listCharacterAccessories(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	versionID := argString(call.Args, "character_version_id")
	if err := s.requireVersion(ctx, call.UserID, versionID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT a.id::text, a.character_version_id::text, a.name, a.category,
		       a.description, a.placement, a.is_signature, a.created_at
		FROM character_accessories a
		JOIN character_versions v ON v.id = a.character_version_id
		JOIN characters c ON c.id = v.character_id
		WHERE a.character_version_id = $1 AND c.user_id = $2
		ORDER BY a.name ASC LIMIT $3 OFFSET $4`, limit, offset, versionID, call.UserID)
}

func (s *Store) deleteCharacterAccessory(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	versionID := argString(call.Args, "character_version_id")
	if err := s.requireVersion(ctx, call.UserID, versionID); err != nil {
		return nil, err
	}
	name, err := requiredString(call.Args, "name")
	if err != nil {
		return nil, err
	}
	return s.execVoid(ctx, `
		DELETE FROM character_accessories a USING character_versions v, characters c
		WHERE a.character_version_id = v.id AND v.id = $1 AND c.id = v.character_id
		  AND c.user_id = $2 AND a.name = $3`, versionID, call.UserID, name)
}

func (s *Store) createCharacterImage(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	characterID := argString(call.Args, "character_id")
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	kind, err := enum(call.Args, "kind", "", "2d", "3d")
	if err != nil {
		return nil, err
	}
	if kind == "" {
		return nil, entity.Error("invalid_input", "The kind argument is required.")
	}
	source, err := enum(call.Args, "source", "user_upload", "user_upload", "agent_generated")
	if err != nil {
		return nil, err
	}
	uri, err := requiredString(call.Args, "storage_uri")
	if err != nil {
		return nil, err
	}
	primary := argBool(call.Args, "is_primary", false)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	defer tx.Rollback(ctx)
	if primary {
		if _, err := tx.Exec(ctx, `UPDATE character_images SET is_primary = false WHERE character_id = $1`, characterID); err != nil {
			return nil, entity.ErrUnavailable
		}
	}
	returning := `
		INSERT INTO character_images (character_id, kind, source, storage_uri, mime_type,
		                              description, is_primary, uploaded_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id::text, character_id::text, kind, source, storage_uri, mime_type,
		          description, is_primary, uploaded_by::text, created_at`
	var row map[string]any
	if primary {
		row, err = queryOneFrom(ctx, tx, returning, characterID, kind, source, uri,
			optionalString(call.Args, "mime_type"), optionalString(call.Args, "description"),
			primary, call.UserID)
	} else {
		row, err = queryOneFrom(ctx, tx, returning, characterID, kind, source, uri,
			optionalString(call.Args, "mime_type"), optionalString(call.Args, "description"),
			false, call.UserID)
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, entity.ErrUnavailable
	}
	return row, nil
}

func (s *Store) listCharacterImages(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	characterID := argString(call.Args, "character_id")
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT i.id::text, i.character_id::text, i.kind, i.source, i.storage_uri,
		       i.mime_type, i.description, i.is_primary, i.uploaded_by::text, i.created_at
		FROM character_images i JOIN characters c ON c.id = i.character_id
		WHERE i.character_id = $1 AND c.user_id = $2
		ORDER BY i.is_primary DESC, i.created_at DESC LIMIT $3 OFFSET $4`,
		limit, offset, characterID, call.UserID)
}

func (s *Store) setPrimaryCharacterImage(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	imageID := argString(call.Args, "image_id")
	if err := s.requireImage(ctx, call.UserID, imageID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		WITH cleared AS (
			UPDATE character_images SET is_primary = false
			WHERE character_id = (SELECT character_id FROM character_images WHERE id = $1)
			RETURNING 1
		)
		UPDATE character_images SET is_primary = true WHERE id = $1
		RETURNING id::text, character_id::text, kind, source, storage_uri,
		          mime_type, description, is_primary, uploaded_by::text, created_at`, imageID)
}

func (s *Store) archiveCharacterImage(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	imageID := argString(call.Args, "image_id")
	if err := s.requireImage(ctx, call.UserID, imageID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		UPDATE character_images SET
			is_primary = false,
			description = CASE WHEN description LIKE '[archived]%'
			                  THEN description ELSE '[archived] ' || coalesce(description, '') END
		WHERE id = $1
		RETURNING id::text, character_id::text, kind, source, storage_uri,
		          mime_type, description, is_primary, uploaded_by::text, created_at`, imageID)
}

func (s *Store) createCharacterEditRequest(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	characterID := argString(call.Args, "character_id")
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	instruction, err := requiredString(call.Args, "instruction")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO character_edit_requests (character_id, requested_by, instruction)
		VALUES ($1, $2, $3)
		RETURNING id::text, character_id::text, requested_by::text, instruction,
		          status, created_at, resolved_at`, characterID, call.UserID, instruction)
}

func (s *Store) updateCharacterEditRequest(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	requestID := argString(call.Args, "request_id")
	if err := s.requireEditRequest(ctx, call.UserID, requestID, false); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "pending", "applied", "rejected")
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, entity.Error("invalid_input", "The status argument is required.")
	}
	return s.queryOne(ctx, `
		UPDATE character_edit_requests SET status = $3,
			resolved_at = CASE WHEN $3 IN ('applied', 'rejected') THEN now() ELSE resolved_at END
		WHERE id = $1
		RETURNING id::text, character_id::text, requested_by::text, instruction,
		          status, created_at, resolved_at`, requestID, call.UserID, status)
}

func (s *Store) linkSeriesCharacter(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	characterID := argString(call.Args, "character_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO series_characters (series_id, character_id, role_in_series)
		VALUES ($1, $2, $3)
		ON CONFLICT (series_id, character_id)
		DO UPDATE SET role_in_series = EXCLUDED.role_in_series
		RETURNING series_id::text, character_id::text, role_in_series`,
		seriesID, characterID, optionalString(call.Args, "role_in_series"))
}

func (s *Store) listSeriesCharacters(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT c.id::text, c.name, c.role, c.status, sc.role_in_series
		FROM series_characters sc
		JOIN characters c ON c.id = sc.character_id
		JOIN series s ON s.id = sc.series_id
		WHERE sc.series_id = $1 AND s.user_id = $2 AND c.user_id = $2
		ORDER BY c.name ASC LIMIT $3 OFFSET $4`, limit, offset, seriesID, call.UserID)
}
