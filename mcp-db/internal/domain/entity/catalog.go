package entity

import "strings"

func tool(name, accessMode, requiredScope string, approvalAware bool, description string) Tool {
	parts := strings.SplitN(name, ".", 2)
	entityName := parts[0]
	action := ""
	if len(parts) == 2 {
		action = parts[1]
	}
	return Tool{
		Name:          name,
		Entity:        entityName,
		Action:        action,
		AccessMode:    accessMode,
		RequiredScope: strings.Split(requiredScope, ","),
		ApprovalAware: approvalAware,
		Description:   description,
	}
}

var Catalog = []Tool{
	tool("series.create", AccessWrite, "user_id", false, "Create a series for the verified user."),
	tool("series.get", AccessRead, "user_id,series_id", false, "Read one owned series."),
	tool("series.list", AccessRead, "user_id", false, "List the user's series."),
	tool("series.update", AccessWrite, "user_id,series_id", false, "Update mutable series metadata."),
	tool("episodes.create", AccessWrite, "user_id,series_id", false, "Create an episode in an owned series."),
	tool("episodes.get", AccessRead, "user_id,episode_id", false, "Read one owned episode."),
	tool("episodes.list", AccessRead, "user_id,series_id", false, "List episodes in an owned series."),
	tool("episodes.update_status", AccessWrite, "user_id,episode_id", false, "Update an episode's lifecycle status."),
	tool("workflow_runs.create", AccessWrite, "user_id", false, "Create a workflow run."),
	tool("workflow_runs.get", AccessRead, "user_id,run_id", false, "Read one owned workflow run."),
	tool("workflow_runs.list", AccessRead, "user_id", false, "List the user's workflow runs."),
	tool("workflow_runs.update_status", AccessWrite, "user_id,run_id", false, "Update a workflow run's status."),
	tool("workflow_tasks.create", AccessWrite, "user_id,run_id", false, "Create a task in an owned run."),
	tool("workflow_tasks.get", AccessRead, "user_id,task_id", false, "Read one owned workflow task."),
	tool("workflow_tasks.list", AccessRead, "user_id,run_id", false, "List tasks in an owned run."),
	tool("workflow_tasks.update", AccessWrite, "user_id,task_id", false, "Update a workflow task."),
	tool("approvals.create", AccessWrite, "user_id,run_id", false, "Record a human approval decision."),
	tool("approvals.list", AccessRead, "user_id,run_id", false, "List approval decisions for an owned run."),
	tool("users.get_identity", AccessRead, "user_id", false, "Read an identity projection without credentials."),
	tool("stories.create_draft", AccessWrite, "user_id,episode_id", false, "Create a new story draft version."),
	tool("stories.get", AccessRead, "user_id,story_id", false, "Read one owned story version."),
	tool("stories.get_approved", AccessRead, "user_id,story_id", true, "Read an owned story version only when approved."),
	tool("stories.list_versions", AccessRead, "user_id,episode_id", false, "List story versions for an owned episode."),
	tool("stories.set_status", AccessWrite, "user_id,story_id", false, "Move a story version through confirmation states."),
	tool("story_characters.link", AccessWrite, "user_id,story_id,character_id", false, "Link an owned character to a story version."),
	tool("story_characters.list", AccessRead, "user_id,story_id", false, "List characters linked to an owned story."),
	tool("story_edit_requests.create", AccessWrite, "user_id,story_id", false, "Record a human edit request for a story."),
	tool("story_edit_requests.update_status", AccessWrite, "user_id,request_id", false, "Resolve an owned story edit request."),
	tool("titles.create", AccessWrite, "user_id,story_id", false, "Add a title to an owned story."),
	tool("titles.list", AccessRead, "user_id,story_id", false, "List titles for an owned story."),
	tool("titles.set_primary", AccessWrite, "user_id,story_id,title_id", false, "Set the primary title atomically."),
	tool("characters.create", AccessWrite, "user_id", false, "Create an owned character."),
	tool("characters.get", AccessRead, "user_id,character_id", false, "Read one owned character."),
	tool("characters.list", AccessRead, "user_id", false, "List the user's characters."),
	tool("characters.update", AccessWrite, "user_id,character_id", false, "Update mutable character metadata."),
	tool("characters.set_status", AccessWrite, "user_id,character_id", false, "Update a character's lifecycle status."),
	tool("character_versions.create", AccessWrite, "user_id,character_id", false, "Create a new character version."),
	tool("character_versions.get", AccessRead, "user_id,character_version_id", false, "Read one owned character version."),
	tool("character_versions.get_approved", AccessRead, "user_id,character_version_id", true, "Read an owned character version only when approved."),
	tool("character_versions.list", AccessRead, "user_id,character_id", false, "List versions of an owned character."),
	tool("character_versions.set_status", AccessWrite, "user_id,character_version_id", false, "Move a character version through confirmation states."),
	tool("character_attributes.upsert", AccessWrite, "user_id,character_version_id", false, "Upsert one attribute on an owned version."),
	tool("character_attributes.list", AccessRead, "user_id,character_version_id", false, "List attributes of an owned version."),
	tool("character_attributes.delete", AccessWrite, "user_id,character_version_id", false, "Delete one attribute from an owned version."),
	tool("character_accessories.upsert", AccessWrite, "user_id,character_version_id", false, "Upsert one accessory on an owned version."),
	tool("character_accessories.list", AccessRead, "user_id,character_version_id", false, "List accessories of an owned version."),
	tool("character_accessories.delete", AccessWrite, "user_id,character_version_id", false, "Delete one accessory from an owned version."),
	tool("character_images.create", AccessWrite, "user_id,character_id", false, "Store image metadata for an owned character."),
	tool("character_images.list", AccessRead, "user_id,character_id", false, "List images for an owned character."),
	tool("character_images.set_primary", AccessWrite, "user_id,image_id", false, "Set one owned image as primary."),
	tool("character_images.archive", AccessWrite, "user_id,image_id", false, "Archive an owned character image."),
	tool("character_edit_requests.create", AccessWrite, "user_id,character_id", false, "Record a human edit request for a character."),
	tool("character_edit_requests.update_status", AccessWrite, "user_id,request_id", false, "Resolve an owned character edit request."),
	tool("series_characters.link", AccessWrite, "user_id,series_id,character_id", false, "Link an owned character to an owned series."),
	tool("series_characters.list", AccessRead, "user_id,series_id", false, "List characters linked to an owned series."),
	tool("canon_facts.create", AccessWrite, "user_id,series_id", false, "Create a canon fact draft for an owned series."),
	tool("canon_facts.get", AccessRead, "user_id,canon_fact_id", false, "Read one owned canon fact."),
	tool("canon_facts.list_active", AccessRead, "user_id,series_id", true, "List approved, in-effect canon facts."),
	tool("canon_facts.set_status", AccessWrite, "user_id,canon_fact_id", false, "Move a canon fact through confirmation states."),
	tool("canon_facts.supersede", AccessWrite, "user_id,canon_fact_id", false, "Supersede an approved canon fact with a new version."),
	tool("continuity_checks.create", AccessWrite, "user_id,series_id", false, "Record a continuity validation result."),
	tool("continuity_checks.get", AccessRead, "user_id,check_id", false, "Read one owned continuity check."),
	tool("continuity_conflicts.create", AccessWrite, "user_id,check_id", false, "Record a conflict produced by a check."),
	tool("continuity_conflicts.list", AccessRead, "user_id,series_id", false, "List conflicts in an owned series."),
	tool("continuity_conflicts.resolve", AccessWrite, "user_id,conflict_id", false, "Resolve or waive an owned conflict."),
	tool("timeline_events.create", AccessWrite, "user_id,series_id", false, "Add an in-world timeline event."),
	tool("timeline_events.list", AccessRead, "user_id,series_id", false, "List timeline events for an owned series."),
	tool("continuity_notes.create", AccessWrite, "user_id,series_id", false, "Add a free-form continuity note."),
	tool("continuity_notes.list", AccessRead, "user_id,series_id", false, "List continuity notes for an owned series."),
}

var Grants = map[string][]string{
	AgentOrchestrator: {
		"series.create", "series.get", "series.list", "series.update",
		"episodes.create", "episodes.get", "episodes.list", "episodes.update_status",
		"workflow_runs.create", "workflow_runs.get", "workflow_runs.list", "workflow_runs.update_status",
		"workflow_tasks.create", "workflow_tasks.get", "workflow_tasks.list", "workflow_tasks.update",
		"approvals.create", "approvals.list", "users.get_identity",
	},
	AgentStory: {
		"series.get", "episodes.get", "episodes.list",
		"stories.create_draft", "stories.get", "stories.list_versions", "stories.set_status",
		"story_characters.link", "story_characters.list",
		"story_edit_requests.create", "story_edit_requests.update_status",
		"titles.create", "titles.list", "titles.set_primary",
		"characters.get", "characters.list",
		"character_versions.get_approved", "character_attributes.list", "character_accessories.list",
		"continuity_notes.list", "continuity_notes.create",
	},
	AgentCharacter: {
		"series.get", "series_characters.link", "series_characters.list",
		"characters.create", "characters.get", "characters.list", "characters.update", "characters.set_status",
		"character_versions.create", "character_versions.get", "character_versions.list", "character_versions.set_status",
		"character_attributes.upsert", "character_attributes.list", "character_attributes.delete",
		"character_accessories.upsert", "character_accessories.list", "character_accessories.delete",
		"character_images.create", "character_images.list", "character_images.set_primary", "character_images.archive",
		"character_edit_requests.create", "character_edit_requests.update_status",
	},
	AgentContinuity: {
		"series.get", "episodes.get", "episodes.list",
		"stories.get_approved", "character_versions.get_approved", "character_attributes.list",
		"character_accessories.list", "series_characters.list",
		"canon_facts.create", "canon_facts.get", "canon_facts.list_active", "canon_facts.set_status",
		"canon_facts.supersede", "continuity_checks.create", "continuity_checks.get",
		"continuity_conflicts.create", "continuity_conflicts.list", "continuity_conflicts.resolve",
		"timeline_events.create", "timeline_events.list",
		"continuity_notes.create", "continuity_notes.list",
	},
}

func ToolByName(name string) (Tool, bool) {
	for _, item := range Catalog {
		if item.Name == name {
			return item, true
		}
	}
	return Tool{}, false
}
