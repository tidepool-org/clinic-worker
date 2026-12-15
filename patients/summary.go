package patients

import (
	"math"

	clinics "github.com/tidepool-org/clinic/client"
	summaries "github.com/tidepool-org/go-common/clients/summary"
)

// sufficientSingleDayUse reports whether percent, the fraction of a day with CGM data,
// rounds half to even to at least 70%. That is where the clinic service's TIDE report draws
// the line for low CGM wear, so a day that qualifies is reported with the time in range
// percentages the other TIDE categories need.
func sufficientSingleDayUse(percent float64) bool {
	return math.RoundToEven(percent*100) >= 70
}

func ExportCGMPeriod(period summaries.GlucosePeriodV5, i int) clinics.CgmPeriodV1 {
	destPeriod := clinics.CgmPeriodV1{
		AverageDailyRecords:           &period.AverageDailyRecords,
		AverageDailyRecordsDelta:      &period.Delta.AverageDailyRecords,
		DaysWithData:                  period.DaysWithData,
		DaysWithDataDelta:             period.Delta.DaysWithData,
		HasAverageDailyRecords:        period.AverageDailyRecords != 0,
		HasTimeCGMUseMinutes:          period.Total.Minutes != 0,
		HasTimeCGMUseRecords:          period.Total.Records != 0,
		HasTimeInAnyHighMinutes:       period.InAnyHigh.Minutes != 0,
		HasTimeInAnyHighRecords:       period.InAnyHigh.Records != 0,
		HasTimeInAnyLowMinutes:        period.InAnyLow.Minutes != 0,
		HasTimeInAnyLowRecords:        period.InAnyLow.Records != 0,
		HasTimeInExtremeHighMinutes:   period.InExtremeHigh.Minutes != 0,
		HasTimeInExtremeHighRecords:   period.InExtremeHigh.Records != 0,
		HasTimeInHighMinutes:          period.InHigh.Minutes != 0,
		HasTimeInHighRecords:          period.InHigh.Records != 0,
		HasTimeInLowMinutes:           period.InLow.Minutes != 0,
		HasTimeInLowRecords:           period.InLow.Records != 0,
		HasTimeInTargetMinutes:        period.InTarget.Minutes != 0,
		HasTimeInTargetRecords:        period.InTarget.Records != 0,
		HasTimeInVeryHighMinutes:      period.InVeryHigh.Minutes != 0,
		HasTimeInVeryHighRecords:      period.InVeryHigh.Records != 0,
		HasTimeInVeryLowMinutes:       period.InVeryLow.Minutes != 0,
		HasTimeInVeryLowRecords:       period.InVeryLow.Records != 0,
		HasTotalRecords:               period.Total.Records != 0,
		HoursWithData:                 period.HoursWithData,
		HoursWithDataDelta:            period.Delta.HoursWithData,
		TimeCGMUseMinutes:             &period.Total.Minutes,
		TimeCGMUseMinutesDelta:        &period.Delta.Total.Minutes,
		TimeCGMUseRecords:             &period.Total.Records,
		TimeCGMUseRecordsDelta:        &period.Delta.Total.Records,
		TimeInAnyHighMinutes:          &period.InAnyHigh.Minutes,
		TimeInAnyHighMinutesDelta:     &period.Delta.InAnyHigh.Minutes,
		TimeInAnyHighRecords:          &period.InAnyHigh.Records,
		TimeInAnyHighRecordsDelta:     &period.Delta.InAnyHigh.Records,
		TimeInAnyLowMinutes:           &period.InAnyLow.Minutes,
		TimeInAnyLowMinutesDelta:      &period.Delta.InAnyLow.Minutes,
		TimeInAnyLowRecords:           &period.InAnyLow.Records,
		TimeInAnyLowRecordsDelta:      &period.Delta.InAnyLow.Records,
		TimeInExtremeHighMinutes:      &period.InExtremeHigh.Minutes,
		TimeInExtremeHighMinutesDelta: &period.Delta.InExtremeHigh.Minutes,
		TimeInExtremeHighRecords:      &period.InExtremeHigh.Records,
		TimeInExtremeHighRecordsDelta: &period.Delta.InExtremeHigh.Records,
		TimeInHighMinutes:             &period.InHigh.Minutes,
		TimeInHighMinutesDelta:        &period.Delta.InHigh.Minutes,
		TimeInHighRecords:             &period.InHigh.Records,
		TimeInHighRecordsDelta:        &period.Delta.InHigh.Records,
		TimeInLowMinutes:              &period.InLow.Minutes,
		TimeInLowMinutesDelta:         &period.Delta.InLow.Minutes,
		TimeInLowRecords:              &period.InLow.Records,
		TimeInLowRecordsDelta:         &period.Delta.InLow.Records,
		TimeInTargetMinutes:           &period.InTarget.Minutes,
		TimeInTargetMinutesDelta:      &period.Delta.InTarget.Minutes,
		TimeInTargetRecords:           &period.InTarget.Records,
		TimeInTargetRecordsDelta:      &period.Delta.InTarget.Records,
		TimeInVeryHighMinutes:         &period.InVeryHigh.Minutes,
		TimeInVeryHighMinutesDelta:    &period.Delta.InVeryHigh.Minutes,
		TimeInVeryHighRecords:         &period.InVeryHigh.Records,
		TimeInVeryHighRecordsDelta:    &period.Delta.InVeryHigh.Records,
		TimeInVeryLowMinutes:          &period.InVeryLow.Minutes,
		TimeInVeryLowMinutesDelta:     &period.Delta.InVeryLow.Minutes,
		TimeInVeryLowRecords:          &period.InVeryLow.Records,
		TimeInVeryLowRecordsDelta:     &period.Delta.InVeryLow.Records,
		TotalRecords:                  &period.Total.Records,
		TotalRecordsDelta:             &period.Delta.Total.Records,
		Min:                           period.Min,
		MinDelta:                      period.Delta.Min,
		Max:                           period.Max,
		MaxDelta:                      period.Delta.Max,
	}

	// reconstruct some previous period values for comparison later
	deltaPeriodTotalRecords := period.Total.Records - period.Delta.Total.Records
	deltaPeriodTimeCGMUsePercent := period.Total.Percent - period.Delta.Total.Percent
	deltaPeriodTimeCGMUseMinutes := period.Total.Minutes - period.Delta.Total.Minutes

	// The following provides concessions to allow patient list sorting and filtering according to
	// certain eligibility requirements, notably:
	// - TIR percent only is visible in the frontend if >1d of data, or 70% cgm use on
	//   single day metrics, rounded half to even as the frontend displays it
	// - GMI requires >70% cgm use
	// - All percentages should be nil if 0 TotalRecords, as they would have been before schema v5
	// - All delta percentages should be nil if both periods do not fulfill their respective requirements above
	if *destPeriod.TotalRecords != 0 {
		destPeriod.HasTimeCGMUsePercent = true
		destPeriod.HasAverageGlucoseMmol = true
		destPeriod.TimeCGMUsePercent = &period.Total.Percent
		destPeriod.AverageGlucoseMmol = &period.AverageGlucoseMmol
		destPeriod.StandardDeviation = period.StandardDeviation
		destPeriod.CoefficientOfVariation = period.CoefficientOfVariation

		if deltaPeriodTotalRecords != 0 {
			destPeriod.TimeCGMUsePercentDelta = &period.Delta.Total.Percent
			destPeriod.AverageGlucoseMmolDelta = &period.Delta.AverageGlucoseMmol
			destPeriod.StandardDeviationDelta = period.Delta.StandardDeviation
			destPeriod.CoefficientOfVariationDelta = period.Delta.CoefficientOfVariation
		}

		// if we are storing under 1d, apply 70% rule to TimeIn*
		// if we are storing over 1d, check for 24h cgm use
		if (i <= 1 && sufficientSingleDayUse(*destPeriod.TimeCGMUsePercent)) ||
			(i > 1 && *destPeriod.TimeCGMUseMinutes > 1440) {
			destPeriod.HasTimeInTargetPercent = true
			destPeriod.TimeInTargetPercent = &period.InTarget.Percent

			destPeriod.HasTimeInLowPercent = true
			destPeriod.TimeInLowPercent = &period.InLow.Percent

			destPeriod.HasTimeInVeryLowPercent = true
			destPeriod.TimeInVeryLowPercent = &period.InVeryLow.Percent

			destPeriod.HasTimeInAnyLowPercent = true
			destPeriod.TimeInAnyLowPercent = &period.InAnyLow.Percent

			destPeriod.HasTimeInHighPercent = true
			destPeriod.TimeInHighPercent = &period.InHigh.Percent

			destPeriod.HasTimeInVeryHighPercent = true
			destPeriod.TimeInVeryHighPercent = &period.InVeryHigh.Percent

			destPeriod.HasTimeInExtremeHighPercent = true
			destPeriod.TimeInExtremeHighPercent = &period.InExtremeHigh.Percent

			destPeriod.HasTimeInAnyHighPercent = true
			destPeriod.TimeInAnyHighPercent = &period.InAnyHigh.Percent

			// add deltas if delta period fulfills requirements as well
			if (i <= 1 && sufficientSingleDayUse(deltaPeriodTimeCGMUsePercent)) ||
				(i > 1 && deltaPeriodTimeCGMUseMinutes > 1440) {
				destPeriod.TimeInTargetPercentDelta = &period.Delta.InTarget.Percent
				destPeriod.TimeInLowPercentDelta = &period.Delta.InLow.Percent
				destPeriod.TimeInVeryLowPercentDelta = &period.Delta.InVeryLow.Percent
				destPeriod.TimeInAnyLowPercentDelta = &period.Delta.InAnyLow.Percent
				destPeriod.TimeInHighPercentDelta = &period.Delta.InHigh.Percent
				destPeriod.TimeInVeryHighPercentDelta = &period.Delta.InVeryHigh.Percent
				destPeriod.TimeInExtremeHighPercentDelta = &period.Delta.InExtremeHigh.Percent
				destPeriod.TimeInAnyHighPercentDelta = &period.Delta.InAnyHigh.Percent
			}
		}

		// GMI should only be present if CGM use % is >70% so that they are filtered to the bottom on GMI queries.
		if *destPeriod.TimeCGMUsePercent > 0.7 {
			destPeriod.HasGlucoseManagementIndicator = true
			destPeriod.GlucoseManagementIndicator = &period.GlucoseManagementIndicator

			// add deltas if delta period fulfills requirements as well
			if deltaPeriodTimeCGMUsePercent > 0.7 {
				destPeriod.GlucoseManagementIndicatorDelta = &period.Delta.GlucoseManagementIndicator
			}
		}

	}

	return destPeriod
}

func ExportBGMPeriod(period summaries.GlucosePeriodV5) clinics.BgmPeriodV1 {
	destPeriod := clinics.BgmPeriodV1{
		AverageDailyRecords:           &period.AverageDailyRecords,
		AverageDailyRecordsDelta:      &period.Delta.AverageDailyRecords,
		HasAverageDailyRecords:        period.AverageDailyRecords != 0,
		HasTimeInAnyHighRecords:       period.InAnyHigh.Records != 0,
		HasTimeInAnyLowRecords:        period.InAnyLow.Records != 0,
		HasTimeInExtremeHighRecords:   period.InExtremeHigh.Records != 0,
		HasTimeInHighRecords:          period.InHigh.Records != 0,
		HasTimeInLowRecords:           period.InLow.Records != 0,
		HasTimeInTargetRecords:        period.InTarget.Records != 0,
		HasTimeInVeryHighRecords:      period.InVeryHigh.Records != 0,
		HasTimeInVeryLowRecords:       period.InVeryLow.Records != 0,
		HasTotalRecords:               period.Total.Records != 0,
		TimeInAnyHighRecords:          &period.InAnyHigh.Records,
		TimeInAnyHighRecordsDelta:     &period.Delta.InAnyHigh.Records,
		TimeInAnyLowRecords:           &period.InAnyLow.Records,
		TimeInAnyLowRecordsDelta:      &period.Delta.InAnyLow.Records,
		TimeInExtremeHighRecords:      &period.InExtremeHigh.Records,
		TimeInExtremeHighRecordsDelta: &period.Delta.InExtremeHigh.Records,
		TimeInHighRecords:             &period.InHigh.Records,
		TimeInHighRecordsDelta:        &period.Delta.InHigh.Records,
		TimeInLowRecords:              &period.InLow.Records,
		TimeInLowRecordsDelta:         &period.Delta.InLow.Records,
		TimeInTargetRecords:           &period.InTarget.Records,
		TimeInTargetRecordsDelta:      &period.Delta.InTarget.Records,
		TimeInVeryHighRecords:         &period.InVeryHigh.Records,
		TimeInVeryHighRecordsDelta:    &period.Delta.InVeryHigh.Records,
		TimeInVeryLowRecords:          &period.InVeryLow.Records,
		TimeInVeryLowRecordsDelta:     &period.Delta.InVeryLow.Records,
		TotalRecords:                  &period.Total.Records,
		DaysWithData:                  period.DaysWithData,
		DaysWithDataDelta:             period.Delta.DaysWithData,
		TotalRecordsDelta:             &period.Delta.Total.Records,
		Min:                           period.Min,
		MinDelta:                      period.Delta.Min,
		Max:                           period.Max,
		MaxDelta:                      period.Delta.Max,
	}

	// reconstruct previous period total records for comparison later
	deltaPeriodTotalRecords := period.Total.Records - period.Delta.Total.Records

	// percentages should stay nil unless there is records, but schema >5 removed all optional pointers
	if *destPeriod.TotalRecords != 0 {
		destPeriod.HasTimeInTargetPercent = true
		destPeriod.TimeInTargetPercent = &period.InTarget.Percent

		destPeriod.HasTimeInLowPercent = true
		destPeriod.TimeInLowPercent = &period.InLow.Percent

		destPeriod.HasTimeInVeryLowPercent = true
		destPeriod.TimeInVeryLowPercent = &period.InVeryLow.Percent

		destPeriod.HasTimeInAnyLowPercent = true
		destPeriod.TimeInAnyLowPercent = &period.InAnyLow.Percent

		destPeriod.HasTimeInHighPercent = true
		destPeriod.TimeInHighPercent = &period.InHigh.Percent

		destPeriod.HasTimeInVeryHighPercent = true
		destPeriod.TimeInVeryHighPercent = &period.InVeryHigh.Percent

		destPeriod.HasTimeInExtremeHighPercent = true
		destPeriod.TimeInExtremeHighPercent = &period.InExtremeHigh.Percent

		destPeriod.HasTimeInAnyHighPercent = true
		destPeriod.TimeInAnyHighPercent = &period.InAnyHigh.Percent

		destPeriod.HasAverageGlucoseMmol = true
		destPeriod.AverageGlucoseMmol = &period.AverageGlucoseMmol

		if deltaPeriodTotalRecords != 0 {
			destPeriod.TimeInTargetPercentDelta = &period.Delta.InTarget.Percent
			destPeriod.TimeInLowPercentDelta = &period.Delta.InLow.Percent
			destPeriod.TimeInVeryLowPercentDelta = &period.Delta.InVeryLow.Percent
			destPeriod.TimeInAnyLowPercentDelta = &period.Delta.InAnyLow.Percent
			destPeriod.TimeInHighPercentDelta = &period.Delta.InHigh.Percent
			destPeriod.TimeInVeryHighPercentDelta = &period.Delta.InVeryHigh.Percent
			destPeriod.TimeInExtremeHighPercentDelta = &period.Delta.InExtremeHigh.Percent
			destPeriod.TimeInAnyHighPercentDelta = &period.Delta.InAnyHigh.Percent
			destPeriod.AverageGlucoseMmolDelta = &period.Delta.AverageGlucoseMmol
		}
	}

	if period.Total.Records >= 30 && period.DaysWithData >= 7 {
		destPeriod.StandardDeviation = &period.StandardDeviation
		destPeriod.StandardDeviationDelta = &period.Delta.StandardDeviation
		destPeriod.CoefficientOfVariation = &period.CoefficientOfVariation
		destPeriod.CoefficientOfVariationDelta = &period.Delta.CoefficientOfVariation
	}

	return destPeriod
}
