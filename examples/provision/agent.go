package provision

import (
	"fmt"

	"github.com/HesandaLiyanage/anchor"
)

const (
	// AgentName is the registered name of the Provisr-style provision agent.
	AgentName = "provision"
	// AgentVersion is the registered version of the provision agent.
	AgentVersion = "v1"
)

// Request is the input payload for ProvisionAgent.
type Request struct {
	Team        string `json:"team"`
	Environment string `json:"environment"`
	OwnerEmail  string `json:"owner_email"`
}

// Plan is the structured output produced by the planning LLM step.
type Plan struct {
	Provider     string `json:"provider"`
	Region       string `json:"region"`
	Instances    int    `json:"instances"`
	InstanceType string `json:"instance_type"`
}

// EmailNotice is the input payload for the notification tool step.
type EmailNotice struct {
	To         string `json:"to"`
	Deployment string `json:"deployment"`
}

// Result is the final output returned by ProvisionAgent.
type Result struct {
	Plan       Plan   `json:"plan"`
	PriceKey   string `json:"price_key"`
	DeployKey  string `json:"deploy_key"`
	EmailKey   string `json:"email_key"`
	DeployDone bool   `json:"deploy_done"`
}

// Agent executes the 4-step walking-skeleton provisioning flow:
// plan (LLM) -> price (Tool) -> deploy (Tool) -> email (Tool).
func Agent(ctx anchor.Context, req Request) (Result, error) {
	prompt := fmt.Sprintf("Plan infrastructure for team=%s env=%s", req.Team, req.Environment)

	plan, err := anchor.LLM[Plan](ctx, "plan", prompt)
	if err != nil {
		return Result{}, err
	}

	price, err := anchor.Tool(ctx, "price", CostTool, plan)
	if err != nil {
		return Result{}, err
	}

	dep, err := anchor.Tool(ctx, "deploy", DeployTool, plan)
	if err != nil {
		return Result{}, err
	}

	email, err := anchor.Tool(ctx, "email", EmailTool, EmailNotice{
		To:         req.OwnerEmail,
		Deployment: dep.IdempotencyKey,
	})
	if err != nil {
		return Result{}, err
	}

	return Result{
		Plan:       plan,
		PriceKey:   price.IdempotencyKey,
		DeployKey:  dep.IdempotencyKey,
		EmailKey:   email.IdempotencyKey,
		DeployDone: dep.Status == "applied",
	}, nil
}
