package app

import (
	"context"
	"testing"

	"github.com/SaaS/YouTube/continuity-agent/internal/domain/entity"
)

type fakeStore struct {
	series    map[string]any
	canon     []map[string]any
	checks    []map[string]any
	conflicts []map[string]any
}

func (f *fakeStore) GetSeries(_ context.Context, _, _ string) (map[string]any, error) { return f.series, nil }
func (f *fakeStore) GetEpisode(_ context.Context, _, _ string) (map[string]any, error) { return map[string]any{"id":"ep-1"}, nil }
func (f *fakeStore) ListEpisodes(_ context.Context, _, _ string) ([]map[string]any, error) { return nil, nil }
func (f *fakeStore) GetApprovedStory(_ context.Context, _, _ string) (map[string]any, error) { return map[string]any{"id":"story-1","summary":"approved"}, nil }
func (f *fakeStore) GetApprovedCharacterVersion(_ context.Context, _, _ string) (map[string]any, error) { return map[string]any{"id":"cv-1"}, nil }
func (f *fakeStore) ListCharacterAttributes(_ context.Context, _, _ string) ([]map[string]any, error) { return nil, nil }
func (f *fakeStore) ListCharacterAccessories(_ context.Context, _, _ string) ([]map[string]any, error) { return nil, nil }
func (f *fakeStore) ListSeriesCharacters(_ context.Context, _, _ string) ([]map[string]any, error) { return nil, nil }
func (f *fakeStore) ListActiveCanonFacts(_ context.Context, _, _ string, _ int) ([]map[string]any, error) { return f.canon, nil }
func (f *fakeStore) CreateCanonFact(_ context.Context, _, _ string, fields map[string]any) (map[string]any, error) { fields["id"]="fact-1"; return fields, nil }
func (f *fakeStore) SetCanonFactStatus(_ context.Context, _, factID, status string) (map[string]any, error) { return map[string]any{"id":factID,"status":status}, nil }
func (f *fakeStore) SupersedeCanonFact(_ context.Context, _, factID string, _ map[string]any) (map[string]any, error) { return map[string]any{"id":"fact-2","superseded":factID}, nil }
func (f *fakeStore) CreateContinuityCheck(_ context.Context, _, _ string, fields map[string]any) (map[string]any, error) { fields["id"]="check-1"; f.checks=append(f.checks,fields); return fields, nil }
func (f *fakeStore) GetContinuityCheck(_ context.Context, _, checkID string) (map[string]any, error) { return map[string]any{"id":checkID}, nil }
func (f *fakeStore) CreateContinuityConflict(_ context.Context, _, _ string, fields map[string]any) (map[string]any, error) { fields["id"]="conflict-1"; fields["status"]="open"; f.conflicts=append(f.conflicts,fields); return fields, nil }
func (f *fakeStore) ListContinuityConflicts(_ context.Context, _, _, _ string) ([]map[string]any, error) { return f.conflicts, nil }
func (f *fakeStore) ResolveContinuityConflict(_ context.Context, _, conflictID, status, _ string) (map[string]any, error) { return map[string]any{"id":conflictID,"status":status}, nil }
func (f *fakeStore) CreateTimelineEvent(_ context.Context, _, _ string, fields map[string]any) (map[string]any, error) { return fields, nil }
func (f *fakeStore) ListTimelineEvents(_ context.Context, _, _ string) ([]map[string]any, error) { return nil, nil }
func (f *fakeStore) CreateContinuityNote(_ context.Context, _, _ string, fields map[string]any) (map[string]any, error) { return fields, nil }
func (f *fakeStore) ListContinuityNotes(_ context.Context, _, _ string) ([]map[string]any, error) { return []map[string]any{{"note":"n1"}}, nil }

type fakeAnalyzer struct{ report entity.ValidationReport; updates []entity.CanonUpdate }
func (f fakeAnalyzer) Validate(_ context.Context, _ entity.ValidationInput) (entity.ValidationReport, error) { return f.report, nil }
func (f fakeAnalyzer) ExtractCanon(_ context.Context, _ entity.CanonInput) ([]entity.CanonUpdate, error) { return f.updates, nil }

type fakeConsultant struct{}
func (fakeConsultant) Consult(_ context.Context, _, _, _ string, _ map[string]any) (map[string]any, error) { return map[string]any{}, nil }

func TestValidateStoryPass(t *testing.T) {
	svc := New(&fakeStore{series: map[string]any{"id":"series-1"}}, fakeAnalyzer{report: entity.ValidationReport{Result: entity.ResultPass, Summary: "ok"}}, fakeConsultant{})
	res := svc.Handle(context.Background(), entity.Task{UserID:"user-1", SeriesID:"series-1", Name:entity.TaskValidateStory, TargetType:entity.TargetStory, TargetID:"story-1"})
	if res.Status != entity.StatusCompleted || res.Result != entity.ResultPass || res.CheckID == "" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestValidateStoryConflicts(t *testing.T) {
	svc := New(&fakeStore{series: map[string]any{"id":"series-1"}}, fakeAnalyzer{report: entity.ValidationReport{Result: entity.ResultConflictsFound, Conflicts: []entity.Conflict{{Description:"bad", Severity:entity.SeverityMajor, OwningAgent:entity.AgentStory, SuggestedResolution:"fix"}}}}, fakeConsultant{})
	res := svc.Handle(context.Background(), entity.Task{UserID:"user-1", SeriesID:"series-1", Name:entity.TaskValidateStory, TargetType:entity.TargetStory, TargetID:"story-1"})
	if res.Result != entity.ResultConflictsFound || len(res.Conflicts) != 1 || res.Conflicts[0].ConflictID == "" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestRecordCanonNeedsApprovedSource(t *testing.T) {
	store := &fakeStore{series: map[string]any{"id":"series-1"}}
	svc := New(store, fakeAnalyzer{updates: []entity.CanonUpdate{{Category:"world", Subject:"Moon", Fact:"Moon is blue"}}}, fakeConsultant{})
	res := svc.Handle(context.Background(), entity.Task{UserID:"user-1", SeriesID:"series-1", Name:entity.TaskRecordCanon, TargetType:entity.TargetStory, StoryID:"story-1"})
	if res.Status != entity.StatusAwaitingConfirmation || len(res.CanonUpdates) != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestResolveBlockingWaiverRequiresConfirmation(t *testing.T) {
	svc := New(&fakeStore{series: map[string]any{"id":"series-1"}}, fakeAnalyzer{}, fakeConsultant{})
	res := svc.Handle(context.Background(), entity.Task{UserID:"user-1", SeriesID:"series-1", Name:entity.TaskResolveConflict, ConflictID:"c1", ResolutionInstruction:"waive this", Fields: map[string]any{"severity":"blocking"}})
	if res.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status=%q want awaiting_confirmation; %+v", res.Status, res)
	}
}
