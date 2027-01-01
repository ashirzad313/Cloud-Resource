package aws

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/freetier"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

type plan struct {
	Type, Status string
	Expires      time.Time
	Credits      struct{ Amount float64 }
}

func (p plan) allowed(now time.Time) bool {
	return p.Type == "FREE" && p.Status == "ACTIVE" && p.Credits.Amount > 0 && p.Expires.After(now.Add(time.Hour))
}

// STS, Free Tier and EC2 use the same credentials provider.
func (c *Client) Account(ctx context.Context) (string, error) {
	out, err := c.identity.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil || !regexp.MustCompile(`^[0-9]{12}$`).MatchString(aws.ToString(out.Account)) {
		return "", vm.ErrForbidden
	}
	return *out.Account, nil
}

func (c *Client) CheckSpending(ctx context.Context, account string, p vm.Profile) error {
	if account == "" || !p.Safe() || c.region != p.Region {
		return vm.ErrForbidden
	}
	info, err := c.billing.GetAccountPlanState(ctx, &freetier.GetAccountPlanStateInput{})
	if err != nil || aws.ToString(info.AccountId) != account || info.AccountPlanRemainingCredits == nil {
		return vm.ErrForbidden
	}
	current := plan{Type: string(info.AccountPlanType), Status: string(info.AccountPlanStatus), Expires: aws.ToTime(info.AccountPlanExpirationDate)}
	current.Credits.Amount = info.AccountPlanRemainingCredits.Amount
	if !current.allowed(time.Now()) {
		return vm.ErrForbidden
	}
	out, err := c.compute.DescribeInstanceTypes(ctx, &ec2.DescribeInstanceTypesInput{InstanceTypes: []types.InstanceType{types.InstanceType(p.InstanceType)}})
	if err != nil || len(out.InstanceTypes) != 1 {
		return vm.ErrForbidden
	}
	t := out.InstanceTypes[0]
	if string(t.InstanceType) != p.InstanceType || !aws.ToBool(t.FreeTierEligible) || t.VCpuInfo == nil || t.MemoryInfo == nil ||
		aws.ToInt32(t.VCpuInfo.DefaultVCpus) != p.CPUCores || aws.ToInt64(t.MemoryInfo.SizeInMiB) != int64(p.MemoryMB) {
		return errors.New("instance eligibility or shape could not be verified")
	}
	return nil
}
