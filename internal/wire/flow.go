package wire

import (
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

const ResendAfter = 30 * time.Second

type FlowView struct {
	Flow            sqlc.Flow
	Challenge       *sqlc.Challenge
	CodeLength      int32
	Factors         []emailauthnv1.AuthFactor
	CaptchaRequired bool
	Skippable       bool
	Now             time.Time

	PasskeyRequestOptions  string
	PasskeyCreationOptions string
}

func flowState(f sqlc.Flow, now time.Time) emailauthnv1.FlowState {
	if f.State == "active" && !now.Before(f.ExpiresAt) {
		return emailauthnv1.FlowState_FLOW_STATE_EXPIRED
	}
	return EnumOf[emailauthnv1.FlowState](f.State)
}

func Flow(v FlowView) *emailauthnv1.Flow {
	f := v.Flow
	out := emailauthnv1.Flow_builder{
		Name:              proto.String(resource.Format(resource.Flow, f.ProjectID, f.ID)),
		Intent:            EnumOf[emailauthnv1.FlowIntent](f.Intent).Enum(),
		State:             flowState(f, v.Now).Enum(),
		Step:              EnumOf[emailauthnv1.FlowStep](f.Step).Enum(),
		CreateTime:        timestamppb.New(f.CreatedAt),
		ExpireTime:        timestamppb.New(f.ExpiresAt),
		Email:             proto.String(f.Email),
		Factors:           v.Factors,
		RequiredAal:       proto.Int32(int32(f.RequiredAal)),
		Amr:               f.Amr,
		RemainingAttempts: proto.Int32(max(f.MaxFailedAttempts-f.FailedAttempts, 0)),
		Skippable:         proto.Bool(v.Skippable),
		CaptchaRequired:   proto.Bool(v.CaptchaRequired),
		ApprovedElsewhere: proto.Bool(f.ApprovedElsewhere),
	}.Build()
	if v.PasskeyRequestOptions != "" {
		out.SetPasskeyRequestOptions(v.PasskeyRequestOptions)
	}
	if v.PasskeyCreationOptions != "" {
		out.SetPasskeyCreationOptions(v.PasskeyCreationOptions)
	}
	if f.PasswordChangeReason != nil {
		out.SetPasswordChangeReason(EnumOf[emailauthnv1.PasswordChangeReason](*f.PasswordChangeReason))
	}
	if ch := v.Challenge; ch != nil && ch.SupersededAt == nil {
		codeLength := int32(0)
		if ch.Preset != "link_only" {
			codeLength = v.CodeLength
		}
		out.SetEmailChallenge(emailauthnv1.FlowEmailChallenge_builder{
			Preset:            EnumOf[emailauthnv1.EmailPreset](ch.Preset).Enum(),
			CodeLength:        proto.Int32(codeLength),
			ExpireTime:        timestamppb.New(ch.ExpiresAt),
			RemainingAttempts: proto.Int32(max(ch.MaxAttempts-ch.Attempts, 0)),
			ResendTime:        timestamppb.New(ch.CreatedAt.Add(ResendAfter)),
		}.Build())
	}
	if f.Step == "confirm_email" {
		out.SetPendingSocialProvider(PendingSocialProvider(f.UpstreamIdentity))
	}
	if f.Step == "enroll" {
		out.SetEnrollment(emailauthnv1.FlowEnrollment_builder{
			Required: proto.Bool(f.Aal < f.RequiredAal),
			Factors:  v.Factors,
		}.Build())
	}
	return out
}

func LinkApproval(f sqlc.Flow, approvable bool) *emailauthnv1.LinkApproval {
	ip := ""
	if f.IpAddress != nil {
		ip = f.IpAddress.String()
	}
	return emailauthnv1.LinkApproval_builder{
		Intent:     EnumOf[emailauthnv1.FlowIntent](f.Intent).Enum(),
		IpAddress:  proto.String(ip),
		UserAgent:  proto.String(f.UserAgent),
		CreateTime: timestamppb.New(f.CreatedAt),
		Approvable: proto.Bool(approvable),
	}.Build()
}
