package agentmodel

import (
	"valluvapp/dmodels/coremodel"
	"valluvapp/shared"
)

const SCHEMA_NAME = "agent"

const MODULE_NAME = SCHEMA_NAME + shared.MODEL_SUFFIX

const (
	AgentKindOLTP = "oltp"
	AgentKindOLAP = "olap"
)

type PromptAndResponse struct {
	coremodel.Entity
	coremodel.WithAttachments
	Conversation   *Conversation          `rel:"belongs_to"`
	Prompt         string                 `attr:"prompt,notnull,size:8192"`
	Response       string                 `attr:"response,nullable,size:32768"`
	Steps          coremodel.JSON         `attr:"steps,nullable" comment:"UI-renderable step-wise execution details and telemetry for historical replay"`
	RawResponse    string                 `attr:"raw_response,nullable,size:33554432,dbtype:longtext" comment:"Audit-only concatenated raw completions across all 1..N LLM calls in the turn"`
	ToolExecutions []*ToolExecutionDetail `rel:"has_many,nullable"`
}

type ToolExecutionDetail struct {
	coremodel.Entity
	PromptAndResponse *PromptAndResponse `rel:"belongs_to"`
	Input             string             `attr:"input,dbtype:longtext,nullable"`
	Output            string             `attr:"output,dbtype:longtext,nullable"`
}

type Conversation struct {
	coremodel.Entity
	shared.HasUnique      `unique:"ConversationId"`
	shared.HasDisplaySpec `fields:"Title" format:"%s"`
	ConversationId        string               `attr:"conversation_id,size:128,notnull" comment:"Unique conversation identifier (data_ or olap_ prefix + encoded tenant:user:timestamp)"`
	Title                 string               `attr:"title,size:128" comment:"Conversation title (defaults to first 64 chars + ... unless edited by user)"`
	AgentKind             string               `attr:"agent_kind,size:16,nullable" comment:"Discriminator identifying which agent owns this conversation: oltp or olap"`
	Contents              []*PromptAndResponse `rel:"has_many,nullable"`
}
