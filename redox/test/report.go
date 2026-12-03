package test

import (
	"context"

	"github.com/tidepool-org/clinic-worker/report"
)

// ReportGenerator records the parameters of each report and returns the
// sample report.
type ReportGenerator struct {
	Parameters []report.Parameters
}

var _ report.Generator = &ReportGenerator{}

func (g *ReportGenerator) GenerateReport(ctx context.Context, params report.Parameters) (*report.Report, error) {
	g.Parameters = append(g.Parameters, params)
	return report.NewSampleReportGenerator().GenerateReport(ctx, params)
}
