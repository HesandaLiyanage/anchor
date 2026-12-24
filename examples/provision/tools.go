package provision

import (
	"encoding/json"

	"github.com/HesandaLiyanage/anchor"
)

// ToolResponse matches the JSON envelope returned by the tool service.
type ToolResponse struct {
	Tool           string          `json:"tool"`
	IdempotencyKey string          `json:"idempotency_key"`
	Status         string          `json:"status"`
	Echo           json.RawMessage `json:"echo"`
}

// CostTool estimates infrastructure cost for a generated plan.
var CostTool = anchor.ToolDef[Plan, ToolResponse]{
	Name: "cost-estimate",
	Mode: anchor.ToolQueryable,
}

// DeployTool provisions infrastructure resources for an approved plan.
var DeployTool = anchor.ToolDef[Plan, ToolResponse]{
	Name: "terraform-deploy",
	Mode: anchor.ToolQueryable,
}

// EmailTool notifies the requester once deployment completes.
var EmailTool = anchor.ToolDef[EmailNotice, ToolResponse]{
	Name: "send-email",
	Mode: anchor.ToolIdempotent,
}
