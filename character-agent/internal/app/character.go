// Package app implements character-agent task handling.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
	"github.com/SaaS/YouTube/character-agent/internal/domain/usecase"
)

// Service handles character tasks through domain ports.
type Service struct {
	store      usecase.CharacterStore
	designer   usecase.Designer
	consultant usecase.Consultant
}

// New creates a Service.
func New(store usecase.CharacterStore, designer usecase.Designer, consultant usecase.Consultant) *Service {
	return &Service{store: store, designer: designer, consultant: consultant}
}

// Handle processes one A2A task and always returns a structured result.
func (s *Service) Handle(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.UserID) == "" {
		return errorResult("", "", "user_id is required")
	}
	switch strings.ToLower(strings.TrimSpace(task.Name)) {
	case entity.TaskDefineCharacter:
		return s.define(ctx, task)
	case entity.TaskReviseCharacter:
		return s.revise(ctx, task)
	case entity.TaskAnalyzeReference:
		return s.analyze(ctx, task)
	case entity.TaskGetCharacter:
		return s.get(ctx, task)
	case entity.TaskPersistFinal:
		return s.persist(ctx, task)
	default:
		return errorResult(task.UserID, task.SeriesID, "unsupported task: "+task.Name)
	}
}

func (s *Service) define(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.Brief) == "" {
		return needsInput(task, "character_brief is required to define a character")
	}
	series, err := s.loadSeries(ctx, task)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	existing, err := s.store.ListCharacters(ctx, task.UserID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("load existing characters: %v", err))
	}
	inputImages, err := validatedImages(task.ReferenceImages)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	observations, err := s.designer.AnalyzeReferences(ctx, inputImages)
	if err != nil {
		return needsInput(task, fmt.Sprintf("reference images could not be analyzed: %v", err))
	}

	design, err := s.designer.Define(ctx, entity.DesignInput{
		Brief:          task.Brief,
		Series:         series,
		Tone:           first(task.Tone, series.Tone),
		TargetAudience: first(task.TargetAudience, series.TargetAudience),
		Language:       first(task.Language, series.Language),
		ArtStyle:       first(task.ArtStyle, series.ArtStyle),
		Constraints:    task.Constraints,
		References:     inputImages,
		Observations:   observations,
	})
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("design character: %v", err))
	}
	if hasCollision(existing, design.Name) {
		return needsInput(task, "a character with that name already exists; provide a different name")
	}

	character, err := s.store.CreateCharacter(ctx, task.UserID, design.Name, design.Role, design.Description, entity.StatusPendingConfirmation)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("create character: %v", err))
	}
	version, err := s.store.CreateVersion(ctx, task.UserID, character.ID, design.Summary, entity.StatusPendingConfirmation)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("create character version: %v", err))
	}
	images, err := s.registerImages(ctx, task.UserID, character.ID, inputImages)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	if err := s.saveDesign(ctx, task.UserID, version.ID, design); err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	if task.SeriesID != "" {
		if err := s.store.LinkSeriesCharacter(ctx, task.UserID, task.SeriesID, character.ID, design.Role); err != nil {
			return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("link character to series: %v", err))
		}
	}

	return s.consultAndBuild(ctx, task, character.ID, version, design, images,
		"Definition saved as a draft awaiting human confirmation.")
}

func (s *Service) revise(ctx context.Context, task entity.Task) entity.Result {
	characterID := first(task.CharacterID, stringField(task.Fields, "character_id", "target_id"))
	if strings.TrimSpace(characterID) == "" {
		return needsInput(task, "character_id is required to revise a character")
	}
	if strings.TrimSpace(task.EditInstruction) == "" {
		return needsInput(task, "edit_instruction is required to revise a character")
	}
	series, err := s.loadSeries(ctx, task)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	character, _, design, images, err := s.loadDefinition(ctx, task, characterID, task.CharacterVersion)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}

	requestID, err := s.store.CreateEditRequest(ctx, task.UserID, character.ID, task.EditInstruction)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("record edit request: %v", err))
	}
	observations, err := s.designer.AnalyzeReferences(ctx, images)
	if err != nil {
		return needsInput(task, fmt.Sprintf("reference images could not be analyzed: %v", err))
	}
	revised, err := s.designer.Revise(ctx, entity.DesignInput{
		Brief:           task.Brief,
		Series:          series,
		Tone:            first(task.Tone, series.Tone),
		TargetAudience:  first(task.TargetAudience, series.TargetAudience),
		Language:        first(task.Language, series.Language),
		ArtStyle:        first(task.ArtStyle, series.ArtStyle),
		Constraints:     task.Constraints,
		References:      images,
		Observations:    observations,
		Current:         design,
		EditInstruction: task.EditInstruction,
	})
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("revise character: %v", err))
	}

	newVersion, err := s.store.CreateVersion(ctx, task.UserID, character.ID, revised.Summary, entity.StatusPendingConfirmation)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("create revised version: %v", err))
	}
	if err := s.saveDesign(ctx, task.UserID, newVersion.ID, revised); err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	if requestID != "" {
		if err := s.store.UpdateEditRequestStatus(ctx, task.UserID, requestID, "applied"); err != nil {
			return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("resolve edit request: %v", err))
		}
	}
	return s.consultAndBuild(ctx, task, character.ID, newVersion, revised, images,
		"Revision saved as a new draft awaiting human confirmation.")
}

func (s *Service) analyze(ctx context.Context, task entity.Task) entity.Result {
	images, err := validatedImages(task.ReferenceImages)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	observations, err := s.designer.AnalyzeReferences(ctx, images)
	if err != nil {
		return needsInput(task, fmt.Sprintf("reference images could not be analyzed: %v", err))
	}
	return entity.Result{
		UserID: task.UserID, SeriesID: task.SeriesID, Profile: observations, Images: images,
		Status: entity.StatusAwaitingConfirmation, Message: "Reference analysis only; no definition was saved.",
	}
}

func (s *Service) get(ctx context.Context, task entity.Task) entity.Result {
	characterID := first(task.CharacterID, stringField(task.Fields, "character_id", "target_id"))
	if strings.TrimSpace(characterID) == "" {
		return needsInput(task, "character_id is required to get a character")
	}
	character, version, design, images, err := s.loadDefinition(ctx, task, characterID, task.CharacterVersion)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	status := entity.StatusAwaitingConfirmation
	if version.Status == entity.StatusApproved {
		status = entity.StatusApproved
	}
	return entity.Result{
		UserID: character.UserID, SeriesID: task.SeriesID, CharacterID: character.ID,
		CharacterVersion: version.Number, Name: design.Name, Profile: design.Profile,
		Accessories: design.Accessories, Images: images, Status: status,
	}
}

func (s *Service) persist(ctx context.Context, task entity.Task) entity.Result {
	characterID := first(task.CharacterID, stringField(task.Fields, "character_id", "target_id"))
	if strings.TrimSpace(characterID) == "" {
		return needsInput(task, "character_id is required to approve a definition")
	}
	character, version, design, images, err := s.loadDefinition(ctx, task, characterID, task.CharacterVersion)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, err.Error())
	}
	if version.Status != entity.StatusApproved {
		if _, err := s.store.SetVersionStatus(ctx, task.UserID, version.ID, entity.StatusApproved); err != nil {
			return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("approve character version: %v", err))
		}
		if _, err := s.store.SetCharacterStatus(ctx, task.UserID, character.ID, entity.StatusApproved); err != nil {
			return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("approve character: %v", err))
		}
	}
	if task.SeriesID != "" {
		if err := s.store.LinkSeriesCharacter(ctx, task.UserID, task.SeriesID, character.ID, design.Role); err != nil {
			return errorResult(task.UserID, task.SeriesID, fmt.Sprintf("link approved character: %v", err))
		}
	}
	s.consult(ctx, task, "canon_updated", map[string]any{
		"character_id":      character.ID,
		"character_version": version.Number,
		"status":            entity.StatusApproved,
		"summary":           version.Summary,
	})
	return entity.Result{
		UserID: character.UserID, SeriesID: task.SeriesID, CharacterID: character.ID,
		CharacterVersion: version.Number, Name: design.Name, Profile: design.Profile,
		Accessories: design.Accessories, Images: images, Status: entity.StatusApproved,
	}
}

func (s *Service) consult(ctx context.Context, task entity.Task, name string, fields map[string]any) {
	if s.consultant == nil {
		return
	}
	for _, agent := range []string{entity.AgentStory, entity.AgentContinuity} {
		_, _ = s.consultant.Consult(ctx, task.UserID, agent, name, fields)
	}
}

func (s *Service) loadSeries(ctx context.Context, task entity.Task) (entity.Series, error) {
	if strings.TrimSpace(task.SeriesID) == "" {
		return entity.Series{}, nil
	}
	series, err := s.store.GetSeries(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return entity.Series{}, fmt.Errorf("load series: %w", err)
	}
	return series, nil
}

func (s *Service) registerImages(ctx context.Context, userID, characterID string, images []entity.ReferenceImage) ([]entity.ReferenceImage, error) {
	result := make([]entity.ReferenceImage, 0, len(images))
	for index, image := range images {
		stored, err := s.store.CreateImage(ctx, userID, characterID, image)
		if err != nil {
			return nil, fmt.Errorf("register reference image: %w", err)
		}
		if index == 0 && stored.ID != "" {
			if err := s.store.SetPrimaryImage(ctx, userID, stored.ID); err != nil {
				return nil, fmt.Errorf("set primary reference image: %w", err)
			}
			stored.IsPrimary = true
		}
		result = append(result, stored)
	}
	return result, nil
}

func (s *Service) loadDefinition(ctx context.Context, task entity.Task, characterID string, versionNumber int) (entity.Character, entity.Version, entity.Design, []entity.ReferenceImage, error) {
	character, err := s.store.GetCharacter(ctx, task.UserID, characterID)
	if err != nil {
		return entity.Character{}, entity.Version{}, entity.Design{}, nil, fmt.Errorf("get character: %w", err)
	}
	versions, err := s.store.ListVersions(ctx, task.UserID, character.ID)
	if err != nil {
		return entity.Character{}, entity.Version{}, entity.Design{}, nil, fmt.Errorf("list character versions: %w", err)
	}
	version, ok := selectVersion(versions, versionNumber)
	if !ok {
		return entity.Character{}, entity.Version{}, entity.Design{}, nil, fmt.Errorf("%w: character version not found", entity.ErrNotFound)
	}
	attributes, err := s.store.ListAttributes(ctx, task.UserID, version.ID)
	if err != nil {
		return entity.Character{}, entity.Version{}, entity.Design{}, nil, fmt.Errorf("list character attributes: %w", err)
	}
	accessories, err := s.store.ListAccessories(ctx, task.UserID, version.ID)
	if err != nil {
		return entity.Character{}, entity.Version{}, entity.Design{}, nil, fmt.Errorf("list character accessories: %w", err)
	}
	images, err := s.store.ListImages(ctx, task.UserID, character.ID)
	if err != nil {
		return entity.Character{}, entity.Version{}, entity.Design{}, nil, fmt.Errorf("list character images: %w", err)
	}
	design := entity.Design{
		Name: character.Name, Role: character.Role, Description: character.Description,
		Summary: version.Summary, Profile: decodeAttributes(attributes), Accessories: accessories,
	}
	return character, version, design, images, nil
}

func (s *Service) saveDesign(ctx context.Context, userID, versionID string, design entity.Design) error {
	for key, value := range design.Profile {
		encoded, err := encodeValue(value)
		if err != nil {
			return fmt.Errorf("encode profile attribute %s: %w", key, err)
		}
		if err := s.store.UpsertAttribute(ctx, userID, versionID, key, encoded); err != nil {
			return fmt.Errorf("save profile attribute %s: %w", key, err)
		}
	}
	for _, accessory := range design.Accessories {
		if strings.TrimSpace(accessory.Name) == "" {
			continue
		}
		if err := s.store.UpsertAccessory(ctx, userID, versionID, accessory); err != nil {
			return fmt.Errorf("save accessory %s: %w", accessory.Name, err)
		}
	}
	return nil
}

func (s *Service) consultAndBuild(ctx context.Context, task entity.Task, characterID string, version entity.Version, design entity.Design, images []entity.ReferenceImage, message string) entity.Result {
	s.consult(ctx, task, "validate_character", map[string]any{
		"character_id":      characterID,
		"character_version": version.Number,
		"name":              design.Name,
		"role":              design.Role,
	})
	return entity.Result{
		UserID: task.UserID, SeriesID: task.SeriesID, CharacterID: characterID,
		CharacterVersion: version.Number, Name: design.Name, Profile: design.Profile,
		Accessories: design.Accessories, Images: images,
		Status: entity.StatusAwaitingConfirmation, Message: message,
	}
}

func validatedImages(images []entity.ReferenceImage) ([]entity.ReferenceImage, error) {
	result := make([]entity.ReferenceImage, 0, len(images))
	for _, image := range images {
		image.Kind = strings.ToLower(strings.TrimSpace(image.Kind))
		if image.Kind != "2d" && image.Kind != "3d" {
			return nil, fmt.Errorf("%w: reference image kind must be 2d or 3d", entity.ErrInvalidRequest)
		}
		if strings.TrimSpace(image.StorageURI) == "" {
			return nil, fmt.Errorf("%w: reference image storage_uri is required", entity.ErrInvalidRequest)
		}
		if strings.TrimSpace(image.Source) == "" {
			image.Source = "user_upload"
		}
		result = append(result, image)
	}
	return result, nil
}

func selectVersion(versions []entity.Version, number int) (entity.Version, bool) {
	var selected entity.Version
	found := false
	for _, version := range versions {
		if number > 0 && version.Number != number {
			continue
		}
		if !found || version.Number > selected.Number {
			selected = version
			found = true
		}
	}
	return selected, found
}

func hasCollision(characters []entity.Character, name string) bool {
	for _, character := range characters {
		if strings.EqualFold(strings.TrimSpace(character.Name), strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

func decodeAttributes(attributes []entity.Attribute) map[string]any {
	profile := map[string]any{}
	for _, attribute := range attributes {
		var value any
		if err := json.Unmarshal([]byte(attribute.Value), &value); err != nil {
			profile[attribute.Key] = attribute.Value
			continue
		}
		profile[attribute.Key] = value
	}
	return profile
}

func encodeValue(value any) (string, error) {
	if text, ok := value.(string); ok {
		return text, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func errorResult(userID, seriesID, message string) entity.Result {
	return entity.Result{UserID: userID, SeriesID: seriesID, Status: entity.StatusError, Error: message}
}

func needsInput(task entity.Task, message string) entity.Result {
	return entity.Result{UserID: task.UserID, SeriesID: task.SeriesID, Status: entity.StatusNeedsInput, Message: message}
}

func first(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func stringField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
