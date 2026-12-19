package wire

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/internal/license"
)

var licenseStates = map[license.State]dashboardv1.LicenseState{
	license.Unchosen:          dashboardv1.LicenseState_LICENSE_STATE_UNLICENSED,
	license.Licensed:          dashboardv1.LicenseState_LICENSE_STATE_LICENSED,
	license.CommunityLicensed: dashboardv1.LicenseState_LICENSE_STATE_COMMUNITY,
	license.FreeTrialLicensed: dashboardv1.LicenseState_LICENSE_STATE_FREE_TRIAL,
	license.FreeTrialEnded:    dashboardv1.LicenseState_LICENSE_STATE_FREE_TRIAL_ENDED,
	license.UpdatesEnded:      dashboardv1.LicenseState_LICENSE_STATE_UPDATES_ENDED,
	license.Revoked:           dashboardv1.LicenseState_LICENSE_STATE_REVOKED,
}

func LicenseStatus(s license.Status) *dashboardv1.LicenseStatus {
	return dashboardv1.LicenseStatus_builder{
		State:          licenseStates[s.State].Enum(),
		License:        s.License,
		TrialStartTime: timestamp(s.TrialStart),
		TrialEndTime:   timestamp(s.TrialEnd),
		ReleaseTime:    timestamp(s.Released),
	}.Build()
}

func timestamp(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
