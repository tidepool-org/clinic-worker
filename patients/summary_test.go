package patients_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/tidepool-org/clinic-worker/patients"
	summaries "github.com/tidepool-org/go-common/clients/summary"
)

var _ = Describe("ExportCGMPeriod", func() {
	var period summaries.GlucosePeriodV5

	BeforeEach(func() {
		period = summaries.GlucosePeriodV5{
			Total:    summaries.GlucoseRangeV5{Records: 230, Minutes: 1152, Percent: 0.8},
			InTarget: summaries.GlucoseRangeV5{Records: 138, Minutes: 691, Percent: 0.6},
			Delta: &summaries.GlucosePeriodDeltaV5{
				Total:    summaries.GlucoseRangeV5{Percent: 0.05},
				InTarget: summaries.GlucoseRangeV5{Percent: 0.02},
			},
		}
	})

	// TIDE rounds use half to even before comparing it with 70%, so a day displayed as 70%
	// use must report the percentages the TIDE categories filter on. A day is 1440 minutes,
	// so 1001 minutes is the least use that rounds to 70%.
	DescribeTable("rounds single day use to a whole percent before comparing it with 70",
		func(minutes int, expected bool) {
			period.Total.Minutes = minutes
			period.Total.Percent = float64(minutes) / 1440
			exported := patients.ExportCGMPeriod(period, 1)
			Expect(exported.HasTimeInTargetPercent).To(Equal(expected))
			Expect(exported.TimeInTargetPercent != nil).To(Equal(expected))
		},
		Entry("50% use", 720, false),
		Entry("69.4% use", 1000, false),
		Entry("69.5% use", 1001, true),
		Entry("69.8% use", 1005, true),
		Entry("exactly 70% use", 1008, true),
		Entry("80% use", 1152, true),
	)

	It("rounds the previous single day's use before reporting deltas", func() {
		// previous use is 0.8 - (0.8 - 1005/1440) = 1005/1440, about 69.8%
		period.Delta.Total.Percent = 0.8 - 1005.0/1440
		exported := patients.ExportCGMPeriod(period, 1)
		Expect(exported.TimeInTargetPercentDelta).ToNot(BeNil())
		Expect(*exported.TimeInTargetPercentDelta).To(Equal(0.02))
		Expect(exported.GlucoseManagementIndicatorDelta).To(BeNil())

		// previous use is 1000/1440, about 69.4%
		period.Delta.Total.Percent = 0.8 - 1000.0/1440
		exported = patients.ExportCGMPeriod(period, 1)
		Expect(exported.TimeInTargetPercentDelta).To(BeNil())
	})

	It("reports longer period time-in-range percentages only above a day of use", func() {
		period.Total.Percent = 0.2

		period.Total.Minutes = 1441
		Expect(patients.ExportCGMPeriod(period, 7).HasTimeInTargetPercent).To(BeTrue())

		period.Total.Minutes = 1440
		Expect(patients.ExportCGMPeriod(period, 7).HasTimeInTargetPercent).To(BeFalse())
	})
})
