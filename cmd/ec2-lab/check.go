package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"time"
)

type plan struct {
	Type    string    `json:"accountPlanType"`
	Status  string    `json:"accountPlanStatus"`
	Expires time.Time `json:"accountPlanExpirationDate"`
	Credits struct {
		Amount float64 `json:"amount"`
	} `json:"accountPlanRemainingCredits"`
}

func (p plan) allowed(now time.Time) bool {
	return p.Type == "FREE" && p.Status == "ACTIVE" && p.Credits.Amount > 0 &&
		p.Expires.After(now.Add(time.Hour))
}

// Use the same named profile for the AWS CLI and Go client. The Free Tier
// service is account-wide. Never switch EC2 regions to make a check pass.
func queryAWS(ctx context.Context, service, op string, dest any) error {
	cmd := exec.CommandContext(ctx, "aws", service, op, "--output", "json",
		"--profile", "cloud-resource", "--region", "eu-north-1", "--no-cli-pager")
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	return json.Unmarshal(out, dest)
}

func accountID(ctx context.Context) (string, error) {
	var caller struct{ Account string }
	if queryAWS(ctx, "sts", "get-caller-identity", &caller) != nil ||
		!regexp.MustCompile(`^[0-9]{12}$`).MatchString(caller.Account) {
		return "", errors.New("cannot establish AWS account; check the temporary session")
	}
	return caller.Account, nil
}

func checkPlan(ctx context.Context) error {
	var p plan
	if queryAWS(ctx, "freetier", "get-account-plan-state", &p) != nil || !p.allowed(time.Now()) {
		return errors.New("launch/start blocked: need a verified active AWS Free account plan with credits and over one hour remaining; check CLI support, session and freetier:GetAccountPlanState")
	}
	return nil
}
