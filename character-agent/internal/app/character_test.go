package app

import (
	"context"
	"fmt"
	"testing"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
)

type fakeStore struct {
	series      map[string]entity.Series
	characters  map[string]entity.Character
	versions    map[string][]entity.Version
	attributes  map[string][]entity.Attribute
	accessories map[string][]entity.Accessory
	images      map[string][]entity.ReferenceImage
	editStatus  map[string]string
	links       []string
	nextID      int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		series:      map[string]entity.Series{},
		characters:  map[string]entity.Character{},
		versions:    map[string][]entity.Version{},
		attributes:  map[string][]entity.Attribute{},
		accessories: map[string][]entity.Accessory{},
		images:      map[string][]entity.ReferenceImage{},
		editStatus:  map[string]string{},
	}
}

func (f *fakeStore) id() string {
	f.nextID++
	return fmt.Sprintf("id-%d", f.nextID)
}

func (f *fakeStore) GetSeries(_ context.Context, userID, seriesID string) (entity.Series, error) {
	series, ok := f.series[seriesID]
	if !ok {
		return entity.Series{}, fmt.Errorf("%w: series", entity.ErrNotFound)
	}
	if series.UserID != userID {
		return entity.Series{}, fmt.Errorf("%w: series", entity.ErrNotFound)
	}
	return series, nil
}

func (f *fakeStore) CreateCharacter(_ context.Context, userID, name, role, description, status string) (entity.Character, error) {
	character := entity.Character{ID: f.id(), UserID: userID, Name: name, Role: role, Description: description, Status: status}
	f.characters[character.ID] = character
	return character, nil
}

func (f *fakeStore) GetCharacter(_ context.Context, userID, characterID string) (entity.Character, error) {
	character, ok := f.characters[characterID]
	if !ok || character.UserID != userID {
		return entity.Character{}, fmt.Errorf("%w: character", entity.ErrNotFound)
	}
	return character, nil
}

func (f *fakeStore) ListCharacters(_ context.Context, userID string) ([]entity.Character, error) {
	characters := []entity.Character{}
	for _, character := range f.characters {
		if character.UserID == userID {
			characters = append(characters, character)
		}
	}
	return characters, nil
}

func (f *fakeStore) SetCharacterStatus(_ context.Context, userID, characterID, status string) (entity.Character, error) {
	character, err := f.GetCharacter(context.Background(), userID, characterID)
	if err != nil {
		return entity.Character{}, err
	}
	character.Status = status
	f.characters[characterID] = character
	return character, nil
}

func (f *fakeStore) CreateVersion(_ context.Context, userID, characterID, summary, status string) (entity.Version, error) {
	version := entity.Version{
		ID: f.id(), CharacterID: characterID, Number: len(f.versions[characterID]) + 1,
		Summary: summary, Status: status,
	}
	f.versions[characterID] = append(f.versions[characterID], version)
	return version, nil
}

func (f *fakeStore) ListVersions(_ context.Context, userID, characterID string) ([]entity.Version, error) {
	if _, err := f.GetCharacter(context.Background(), userID, characterID); err != nil {
		return nil, err
	}
	return f.versions[characterID], nil
}

func (f *fakeStore) SetVersionStatus(_ context.Context, userID, versionID, status string) (entity.Version, error) {
	for characterID, versions := range f.versions {
		for i := range versions {
			if versions[i].ID != versionID {
				continue
			}
			if _, err := f.GetCharacter(context.Background(), userID, characterID); err != nil {
				return entity.Version{}, err
			}
			versions[i].Status = status
			f.versions[characterID] = versions
			return versions[i], nil
		}
	}
	return entity.Version{}, fmt.Errorf("%w: version", entity.ErrNotFound)
}

func (f *fakeStore) UpsertAttribute(_ context.Context, userID, versionID, key, value string) error {
	if !f.ownsVersion(userID, versionID) {
		return fmt.Errorf("%w: version", entity.ErrNotFound)
	}
	f.attributes[versionID] = append(f.attributes[versionID], entity.Attribute{Key: key, Value: value})
	return nil
}

func (f *fakeStore) ListAttributes(_ context.Context, userID, versionID string) ([]entity.Attribute, error) {
	if !f.ownsVersion(userID, versionID) {
		return nil, fmt.Errorf("%w: version", entity.ErrNotFound)
	}
	return f.attributes[versionID], nil
}

func (f *fakeStore) UpsertAccessory(_ context.Context, userID, versionID string, accessory entity.Accessory) error {
	if !f.ownsVersion(userID, versionID) {
		return fmt.Errorf("%w: version", entity.ErrNotFound)
	}
	f.accessories[versionID] = append(f.accessories[versionID], accessory)
	return nil
}

func (f *fakeStore) ListAccessories(_ context.Context, userID, versionID string) ([]entity.Accessory, error) {
	if !f.ownsVersion(userID, versionID) {
		return nil, fmt.Errorf("%w: version", entity.ErrNotFound)
	}
	return f.accessories[versionID], nil
}

func (f *fakeStore) CreateImage(_ context.Context, userID, characterID string, image entity.ReferenceImage) (entity.ReferenceImage, error) {
	if _, err := f.GetCharacter(context.Background(), userID, characterID); err != nil {
		return entity.ReferenceImage{}, err
	}
	image.ID = f.id()
	f.images[characterID] = append(f.images[characterID], image)
	return image, nil
}

func (f *fakeStore) ListImages(_ context.Context, userID, characterID string) ([]entity.ReferenceImage, error) {
	if _, err := f.GetCharacter(context.Background(), userID, characterID); err != nil {
		return nil, err
	}
	return f.images[characterID], nil
}

func (f *fakeStore) SetPrimaryImage(_ context.Context, userID, imageID string) error {
	for characterID, images := range f.images {
		for i := range images {
			if images[i].ID != imageID {
				continue
			}
			if _, err := f.GetCharacter(context.Background(), userID, characterID); err != nil {
				return err
			}
			images[i].IsPrimary = true
			f.images[characterID] = images
			return nil
		}
	}
	return fmt.Errorf("%w: image", entity.ErrNotFound)
}

func (f *fakeStore) CreateEditRequest(_ context.Context, userID, characterID, instruction string) (string, error) {
	if _, err := f.GetCharacter(context.Background(), userID, characterID); err != nil {
		return "", err
	}
	id := f.id()
	f.editStatus[id] = "pending"
	return id, nil
}

func (f *fakeStore) UpdateEditRequestStatus(_ context.Context, userID, requestID, status string) error {
	if _, ok := f.editStatus[requestID]; !ok {
		return fmt.Errorf("%w: edit request", entity.ErrNotFound)
	}
	f.editStatus[requestID] = status
	return nil
}

func (f *fakeStore) LinkSeriesCharacter(_ context.Context, userID, seriesID, characterID, role string) error {
	if _, err := f.GetCharacter(context.Background(), userID, characterID); err != nil {
		return err
	}
	if _, err := f.GetSeries(context.Background(), userID, seriesID); err != nil {
		return err
	}
	f.links = append(f.links, seriesID+":"+characterID+":"+role)
	return nil
}

func (f *fakeStore) ownsVersion(userID, versionID string) bool {
	for characterID, versions := range f.versions {
		for _, version := range versions {
			if version.ID != versionID {
				continue
			}
			_, err := f.GetCharacter(context.Background(), userID, characterID)
			return err == nil
		}
	}
	return false
}

type fakeDesigner struct {
	design entity.Design
}

func (f *fakeDesigner) Define(_ context.Context, _ entity.DesignInput) (entity.Design, error) {
	return f.design, nil
}

func (f *fakeDesigner) Revise(_ context.Context, input entity.DesignInput) (entity.Design, error) {
	design := f.design
	if input.Current.Name != "" {
		design.Name = input.Current.Name
	}
	return design, nil
}

func (f *fakeDesigner) AnalyzeReferences(_ context.Context, images []entity.ReferenceImage) (map[string]any, error) {
	return map[string]any{"appearance": map[string]any{"palette": "teal"}}, nil
}

type fakeConsultant struct {
	calls []string
}

func (f *fakeConsultant) Consult(_ context.Context, _ string, agent, task string, _ map[string]any) (map[string]any, error) {
	f.calls = append(f.calls, agent+":"+task)
	return nil, fmt.Errorf("%w: agent offline", entity.ErrUnavailable)
}

func testDesign() entity.Design {
	return entity.Design{
		Name: "Nova", Role: "protagonist", Description: "A curious cartographer.", Summary: "Map-maker hero.",
		Profile: map[string]any{
			"age":         "12",
			"appearance":  map[string]any{"palette": "teal"},
			"personality": []any{"curious"},
		},
		Accessories: []entity.Accessory{{Name: "Compass", Category: "other", IsSignature: true}},
	}
}

func defineTask() entity.Task {
	return entity.Task{
		UserID: "user-1", Name: entity.TaskDefineCharacter, Brief: "A curious young cartographer.",
		SeriesID: "series-1",
		ReferenceImages: []entity.ReferenceImage{
			{Kind: "2d", StorageURI: "https://example.test/nova.png"},
		},
	}
}

func TestHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		task       entity.Task
		prepare    func(*fakeStore)
		wantStatus string
		wantName   string
		wantError  bool
	}{
		{
			name:       "define character saves a draft",
			task:       defineTask(),
			prepare:    func(f *fakeStore) { f.series["series-1"] = entity.Series{ID: "series-1", UserID: "user-1"} },
			wantStatus: entity.StatusAwaitingConfirmation,
			wantName:   "Nova",
		},
		{
			name:       "define character needs a brief",
			task:       entity.Task{UserID: "user-1", Name: entity.TaskDefineCharacter},
			wantStatus: entity.StatusNeedsInput,
		},
		{
			name:       "unknown task is an error",
			task:       entity.Task{UserID: "user-1", Name: "write_story"},
			wantStatus: entity.StatusError,
			wantError:  true,
		},
		{
			name: "revise character creates a new version",
			task: entity.Task{
				UserID: "user-1", Name: entity.TaskReviseCharacter, CharacterID: "character-1",
				EditInstruction: "add a red scarf",
			},
			prepare: func(f *fakeStore) {
				f.characters["character-1"] = entity.Character{ID: "character-1", UserID: "user-1", Name: "Nova"}
				f.versions["character-1"] = []entity.Version{{ID: "version-1", CharacterID: "character-1", Number: 1, Status: entity.StatusApproved}}
				f.attributes["version-1"] = []entity.Attribute{{Key: "age", Value: "12"}}
			},
			wantStatus: entity.StatusAwaitingConfirmation,
			wantName:   "Nova",
		},
		{
			name: "get character reads the latest definition",
			task: entity.Task{UserID: "user-1", Name: entity.TaskGetCharacter, CharacterID: "character-1"},
			prepare: func(f *fakeStore) {
				f.characters["character-1"] = entity.Character{ID: "character-1", UserID: "user-1", Name: "Nova"}
				f.versions["character-1"] = []entity.Version{{ID: "version-1", CharacterID: "character-1", Number: 3, Status: entity.StatusApproved}}
				f.attributes["version-1"] = []entity.Attribute{{Key: "age", Value: "12"}}
			},
			wantStatus: entity.StatusApproved,
			wantName:   "Nova",
		},
		{
			name: "persist final approves the definition",
			task: entity.Task{
				UserID: "user-1", Name: entity.TaskPersistFinal, CharacterID: "character-1",
				CharacterVersion: 2,
			},
			prepare: func(f *fakeStore) {
				f.characters["character-1"] = entity.Character{ID: "character-1", UserID: "user-1", Name: "Nova", Status: entity.StatusPendingConfirmation}
				f.versions["character-1"] = []entity.Version{
					{ID: "version-1", CharacterID: "character-1", Number: 1, Status: entity.StatusApproved},
					{ID: "version-2", CharacterID: "character-1", Number: 2, Status: entity.StatusPendingConfirmation},
				}
			},
			wantStatus: entity.StatusApproved,
			wantName:   "Nova",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore()
			if test.prepare != nil {
				test.prepare(store)
			}
			consultant := &fakeConsultant{}
			service := New(store, &fakeDesigner{design: testDesign()}, consultant)
			result := service.Handle(context.Background(), test.task)
			if result.Status != test.wantStatus {
				t.Fatalf("status = %q, want %q (error %q)", result.Status, test.wantStatus, result.Error)
			}
			if test.wantName != "" && result.Name != test.wantName {
				t.Fatalf("name = %q, want %q", result.Name, test.wantName)
			}
			if test.wantError == (result.Error == "") {
				t.Fatalf("error = %q, wantError %v", result.Error, test.wantError)
			}
		})
	}
}

func TestDefinePersistsProfileAccessoriesAndImages(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.series["series-1"] = entity.Series{ID: "series-1", UserID: "user-1"}
	service := New(store, &fakeDesigner{design: testDesign()}, &fakeConsultant{})

	result := service.Handle(context.Background(), defineTask())
	if result.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %q", result.Status)
	}
	if len(result.Images) != 1 || !result.Images[0].IsPrimary {
		t.Fatalf("images = %+v", result.Images)
	}
	if result.CharacterVersion != 1 {
		t.Fatalf("version = %d", result.CharacterVersion)
	}
	for characterID, versions := range store.versions {
		if len(versions) != 1 {
			t.Fatalf("versions = %d", len(versions))
		}
		versionID := versions[0].ID
		if len(store.attributes[versionID]) != 3 {
			t.Fatalf("attributes = %d", len(store.attributes[versionID]))
		}
		if len(store.accessories[versionID]) != 1 {
			t.Fatalf("accessories = %d", len(store.accessories[versionID]))
		}
		if len(store.images[characterID]) != 1 {
			t.Fatalf("stored images = %d", len(store.images[characterID]))
		}
	}
	if len(store.links) != 1 {
		t.Fatalf("series links = %v", store.links)
	}
}

func TestDefineRejectsNameCollision(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.series["series-1"] = entity.Series{ID: "series-1", UserID: "user-1"}
	store.characters["character-1"] = entity.Character{ID: "character-1", UserID: "user-1", Name: "nova"}
	service := New(store, &fakeDesigner{design: testDesign()}, &fakeConsultant{})

	result := service.Handle(context.Background(), defineTask())
	if result.Status != entity.StatusNeedsInput {
		t.Fatalf("status = %q, want needs_input", result.Status)
	}
	if len(store.characters) != 1 {
		t.Fatalf("characters = %d", len(store.characters))
	}
}
