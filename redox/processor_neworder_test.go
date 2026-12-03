package redox_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"github.com/tidepool-org/clinic-worker/redox"
	testRedox "github.com/tidepool-org/clinic-worker/redox/test"
	"github.com/tidepool-org/clinic-worker/report"
	"github.com/tidepool-org/clinic-worker/test"
	clinics "github.com/tidepool-org/clinic/client"
	models "github.com/tidepool-org/clinic/redox_models"
	"github.com/tidepool-org/go-common/clients/shoreline"
)

var _ = Describe("NewOrderProcessor", func() {
	var redoxClient *testRedox.RedoxClient
	var clinicCtrl *gomock.Controller
	var clinicClient *clinics.MockClientWithResponsesInterface
	var processor redox.NewOrderProcessor

	BeforeEach(func() {
		redoxClient = testRedox.NewTestRedoxClient("testSourceId", "testSourceName")
		clinicCtrl = gomock.NewController(GinkgoT())
		clinicClient = clinics.NewMockClientWithResponsesInterface(clinicCtrl)
		shorelineClient := &testRedox.ShorelineNoUser{Client: shoreline.NewMock("test")}
		processor = redox.NewNewOrderProcessor(clinicClient, redoxClient, report.NewSampleReportGenerator(), shorelineClient, &testRedox.Seagull{}, zap.NewNop().Sugar())
	})

	Describe("ProcessOrder", func() {
		BeforeEach(func() {
			response := &clinics.EhrMatchResponseV1{}
			matchFixture, err := test.LoadFixture("test/fixtures/clinic_match_response.json")
			Expect(err).ToNot(HaveOccurred())
			Expect(json.Unmarshal(matchFixture, response)).To(Succeed())

			matchResponse := &clinics.MatchClinicAndPatientResponse{
				Body: nil,
				HTTPResponse: &http.Response{
					StatusCode: http.StatusOK,
				},
				JSON200: response,
			}
			clinicClient.EXPECT().
				MatchClinicAndPatientWithResponse(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(matchResponse, nil)
		})

		Context("with subscription order", func() {
			var order models.NewOrder
			var envelope models.MessageEnvelope
			var matchResponse *clinics.MatchClinicAndPatientResponse

			BeforeEach(func() {
				newOrderFixture, err := test.LoadFixture("test/fixtures/subscriptionorder.json")
				Expect(err).ToNot(HaveOccurred())
				Expect(json.Unmarshal(newOrderFixture, &order)).To(Succeed())

				message := bson.Raw{}
				Expect(bson.UnmarshalExtJSON(newOrderFixture, true, &message)).To(Succeed())

				envelope = models.MessageEnvelope{
					Id:      primitive.NewObjectID(),
					Meta:    order.Meta,
					Message: message,
				}
				response := &clinics.EhrMatchResponseV1{}
				matchFixture, err := test.LoadFixture("test/fixtures/subscriptionmatchresponse.json")
				Expect(err).ToNot(HaveOccurred())
				Expect(json.Unmarshal(matchFixture, response)).To(Succeed())

				matchResponse = &clinics.MatchClinicAndPatientResponse{
					Body: nil,
					HTTPResponse: &http.Response{
						StatusCode: http.StatusOK,
					},
					JSON200: response,
				}
			})

			When("clinic settings have ehr tag settings", func() {
				BeforeEach(func() {
					codes := []string{"TIDEPOOL_TAGS"}
					separator := ","
					matchResponse.JSON200.Settings.Tags = clinics.EhrTagsSettingsV1{
						Codes:     &codes,
						Separator: &separator,
					}
					clinicClient.EXPECT().
						MatchClinicAndPatientWithResponse(gomock.Any(), gomock.Any(), gomock.Any()).
						Return(matchResponse, nil)
				})

				It("replaces existing patient tags", func() {
					clinicClient.EXPECT().
						GetClinicWithResponse(gomock.Any(), *matchResponse.JSON200.Clinic.Id).
						Return(&clinics.GetClinicResponse{
							Body: nil,
							HTTPResponse: &http.Response{
								StatusCode: http.StatusOK,
							},
							JSON200: &matchResponse.JSON200.Clinic,
						}, nil)

					clinicClient.EXPECT().UpdatePatientWithResponse(gomock.Any(),
						gomock.Eq(*matchResponse.JSON200.Clinic.Id),
						gomock.Eq(*((*matchResponse.JSON200.Patients)[0]).Id),
						testRedox.MatchArg(func(body clinics.UpdatePatientJSONRequestBody) bool {
							if body.Tags == nil {
								return false
							}
							if len(*body.Tags) != 2 {
								return false
							}
							return testRedox.PatientHasTags(body.Tags, []string{"1", "2"})
						}),
					).Return(&clinics.UpdatePatientResponse{
						Body: nil,
						HTTPResponse: &http.Response{
							StatusCode: http.StatusOK,
						},
						JSON200: &(*matchResponse.JSON200.Patients)[0],
					}, nil)

					Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
				})

				It("creates missing tags", func() {
					t1dId := "1"
					t1dName := "T1D"
					adultId := "3"
					adultName := "ADULT"

					matchResponse.JSON200.Clinic.PatientTags = &[]clinics.PatientTagV1{
						{Id: &t1dId, Name: t1dName, NumPatients: 1},
					}

					clinicClient.EXPECT().
						CreatePatientTagWithResponse(gomock.Any(), *matchResponse.JSON200.Clinic.Id, testRedox.MatchArg(func(body clinics.CreatePatientTagJSONRequestBody) bool {
							return body.Name == "ADULT"
						})).
						Return(&clinics.CreatePatientTagResponse{
							Body: nil,
							HTTPResponse: &http.Response{
								StatusCode: http.StatusOK,
							},
						}, nil)

					updatedClinic := matchResponse.JSON200.Clinic
					updatedClinic.PatientTags = &[]clinics.PatientTagV1{
						{Id: &t1dId, Name: t1dName, NumPatients: 1},
						{Id: &adultId, Name: adultName, NumPatients: 1},
					}

					clinicClient.EXPECT().
						GetClinicWithResponse(gomock.Any(), *matchResponse.JSON200.Clinic.Id).
						Return(&clinics.GetClinicResponse{
							Body: nil,
							HTTPResponse: &http.Response{
								StatusCode: http.StatusOK,
							},
							JSON200: &updatedClinic,
						}, nil)

					clinicClient.EXPECT().UpdatePatientWithResponse(gomock.Any(),
						gomock.Eq(*matchResponse.JSON200.Clinic.Id),
						gomock.Eq(*((*matchResponse.JSON200.Patients)[0]).Id),
						testRedox.MatchArg(func(body clinics.UpdatePatientJSONRequestBody) bool {
							return testRedox.PatientHasTags(body.Tags, []string{"1", "3"})
						}),
					).Return(&clinics.UpdatePatientResponse{
						Body: nil,
						HTTPResponse: &http.Response{
							StatusCode: http.StatusOK,
						},
						JSON200: &(*matchResponse.JSON200.Patients)[0],
					}, nil)

					Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
				})

				It("ignores tags if creation fails with bad request", func() {
					t1dId := "1"
					t1dName := "T1D"
					adultName := "ADULT"

					matchResponse.JSON200.Clinic.PatientTags = &[]clinics.PatientTagV1{
						{Id: &t1dId, Name: t1dName, NumPatients: 1},
					}

					clinicClient.EXPECT().
						CreatePatientTagWithResponse(gomock.Any(), *matchResponse.JSON200.Clinic.Id, testRedox.MatchArg(func(body clinics.CreatePatientTagJSONRequestBody) bool {
							return body.Name == adultName
						})).
						Return(&clinics.CreatePatientTagResponse{
							Body: nil,
							HTTPResponse: &http.Response{
								StatusCode: http.StatusBadRequest,
							},
						}, nil)

					updatedClinic := matchResponse.JSON200.Clinic
					updatedClinic.PatientTags = &[]clinics.PatientTagV1{
						{Id: &t1dId, Name: t1dName, NumPatients: 1},
					}

					clinicClient.EXPECT().
						GetClinicWithResponse(gomock.Any(), *matchResponse.JSON200.Clinic.Id).
						Return(&clinics.GetClinicResponse{
							Body: nil,
							HTTPResponse: &http.Response{
								StatusCode: http.StatusOK,
							},
							JSON200: &updatedClinic,
						}, nil)

					clinicClient.EXPECT().UpdatePatientWithResponse(gomock.Any(),
						gomock.Eq(*matchResponse.JSON200.Clinic.Id),
						gomock.Eq(*((*matchResponse.JSON200.Patients)[0]).Id),
						testRedox.MatchArg(func(body clinics.UpdatePatientJSONRequestBody) bool {
							return testRedox.PatientHasTags(body.Tags, []string{"1"})
						}),
					).Return(&clinics.UpdatePatientResponse{
						Body: nil,
						HTTPResponse: &http.Response{
							StatusCode: http.StatusOK,
						},
						JSON200: &(*matchResponse.JSON200.Patients)[0],
					}, nil)

					Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
				})
			})

			When("clinic settings don't have ehr tag settings", func() {
				BeforeEach(func() {
					clinicClient.EXPECT().
						MatchClinicAndPatientWithResponse(gomock.Any(), gomock.Any(), gomock.Any()).
						Return(matchResponse, nil)
				})

				It("send results, flowsheet and notes when patient and clinic successfully matched", func() {
					Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
					Expect(redoxClient.Sent).To(HaveLen(3))

					var results models.NewResults
					var notes redox.Notes
					var flowsheet models.NewFlowsheet

					for _, payload := range redoxClient.Sent {
						switch payload.(type) {
						case models.NewResults:
							results = payload.(models.NewResults)
						case redox.Notes:
							notes = payload.(redox.Notes)
						case models.NewFlowsheet:
							flowsheet = payload.(models.NewFlowsheet)
						}
					}

					Expect(results).To(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Results"),
							"EventType": Equal("New"),
						}),
					}))

					Expect(flowsheet).To(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Flowsheet"),
							"EventType": Equal("New"),
						}),
					}))

					Expect(notes).To(PointTo(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Notes"),
							"EventType": Equal("New"),
						}),
						"Note": MatchFields(IgnoreExtras, Fields{
							"FileContents": PointTo(Not(BeEmpty())),
						}),
					})))

					Expect(redoxClient.Uploaded).To(BeEmpty())
				})

				It("uploads a file and references it in the note when upload api is enabled", func() {
					redoxClient.SetUploadFileEnabled(true)
					Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
					Expect(redoxClient.Sent).To(HaveLen(3))

					var notes redox.Notes

					for _, payload := range redoxClient.Sent {
						switch payload.(type) {
						case redox.Notes:
							notes = payload.(redox.Notes)
						}
					}

					Expect(redoxClient.Uploaded).To(HaveKey("report.pdf"))
					Expect(notes).To(PointTo(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Notes"),
							"EventType": Equal("New"),
						}),
						"Note": MatchFields(IgnoreExtras, Fields{
							"FileContents": PointTo(Equal("https://blob.redoxengine.com/upload/report.pdf")),
						}),
					})))

				})
			})
		})

		Context("with custodial subscription order", func() {
			var order models.NewOrder
			var envelope models.MessageEnvelope
			var matchResponse *clinics.MatchClinicAndPatientResponse

			BeforeEach(func() {
				newOrderFixture, err := test.LoadFixture("test/fixtures/subscriptionorder.json")
				Expect(err).ToNot(HaveOccurred())
				Expect(json.Unmarshal(newOrderFixture, &order)).To(Succeed())

				message := bson.Raw{}
				Expect(bson.UnmarshalExtJSON(newOrderFixture, true, &message)).To(Succeed())

				envelope = models.MessageEnvelope{
					Id:      primitive.NewObjectID(),
					Meta:    order.Meta,
					Message: message,
				}
				response := &clinics.EhrMatchResponseV1{}
				matchFixture, err := test.LoadFixture("test/fixtures/subscriptionmatchresponse_custodial.json")
				Expect(err).ToNot(HaveOccurred())
				Expect(json.Unmarshal(matchFixture, response)).To(Succeed())

				matchResponse = &clinics.MatchClinicAndPatientResponse{
					Body: nil,
					HTTPResponse: &http.Response{
						StatusCode: http.StatusOK,
					},
					JSON200: response,
				}
				clinicClient.EXPECT().
					MatchClinicAndPatientWithResponse(gomock.Any(), gomock.Any(), gomock.Any()).
					Return(matchResponse, nil)
			})

			It("sets the custodial email address", func() {
				clinicClient.EXPECT().UpdatePatientWithResponse(gomock.Any(),
					gomock.Eq(*matchResponse.JSON200.Clinic.Id),
					gomock.Eq(*((*matchResponse.JSON200.Patients)[0]).Id),
					gomock.Any(),
				).Do(func(ctx context.Context, clinicId, patientId, body any, reqEditors ...any) {
					request, ok := body.(clinics.UpdatePatientJSONRequestBody)
					Expect(ok).To(BeTrue())
					Expect(request.Email).To(PointTo(Equal("test@tidepool.org")))
				}).Return(&clinics.UpdatePatientResponse{
					Body: nil,
					HTTPResponse: &http.Response{
						StatusCode: http.StatusOK,
					},
					JSON200: &(*matchResponse.JSON200.Patients)[0],
				}, nil)

				Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
			})

		})

		Context("with create account and enable reports order", func() {
			var order models.NewOrder
			var envelope models.MessageEnvelope
			var matchResponse *clinics.MatchClinicAndPatientResponse

			BeforeEach(func() {
				newOrderFixture, err := test.LoadFixture("test/fixtures/createandsubscribeorder.json")
				Expect(err).ToNot(HaveOccurred())
				Expect(json.Unmarshal(newOrderFixture, &order)).To(Succeed())

				message := bson.Raw{}
				Expect(bson.UnmarshalExtJSON(newOrderFixture, true, &message)).To(Succeed())

				envelope = models.MessageEnvelope{
					Id:      primitive.NewObjectID(),
					Meta:    order.Meta,
					Message: message,
				}
				response := &clinics.EhrMatchResponseV1{}
				matchFixture, err := test.LoadFixture("test/fixtures/createansubscribematchresponse.json")
				Expect(err).ToNot(HaveOccurred())
				Expect(json.Unmarshal(matchFixture, response)).To(Succeed())

				matchResponse = &clinics.MatchClinicAndPatientResponse{
					Body: nil,
					HTTPResponse: &http.Response{
						StatusCode: http.StatusOK,
					},
					JSON200: response,
				}

			})

			When("patient exists", func() {
				BeforeEach(func() {
					clinicClient.EXPECT().
						MatchClinicAndPatientWithResponse(gomock.Any(), gomock.Any(), gomock.Any()).
						Return(matchResponse, nil).Times(2)
				})

				It("send results, flowsheet and notes when patient and clinic successfully matched", func() {
					Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
					Expect(redoxClient.Sent).To(HaveLen(3))

					var results models.NewResults
					var notes redox.Notes
					var flowsheet models.NewFlowsheet

					for _, payload := range redoxClient.Sent {
						switch payload.(type) {
						case models.NewResults:
							results = payload.(models.NewResults)
						case redox.Notes:
							notes = payload.(redox.Notes)
						case models.NewFlowsheet:
							flowsheet = payload.(models.NewFlowsheet)
						}
					}

					Expect(results).To(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Results"),
							"EventType": Equal("New"),
						}),
					}))

					Expect(flowsheet).To(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Flowsheet"),
							"EventType": Equal("New"),
						}),
					}))

					Expect(notes).To(PointTo(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Notes"),
							"EventType": Equal("New"),
						}),
						"Note": MatchFields(IgnoreExtras, Fields{
							"FileContents": PointTo(Not(BeEmpty())),
						}),
					})))

					Expect(redoxClient.Uploaded).To(BeEmpty())
				})
			})

			When("patient doesn't exist", func() {
				var noMatchResponse *clinics.MatchClinicAndPatientResponse

				BeforeEach(func() {
					response := &clinics.EhrMatchResponseV1{}
					matchFixture, err := test.LoadFixture("test/fixtures/createansubscribenomatchresponse.json")
					Expect(err).ToNot(HaveOccurred())
					Expect(json.Unmarshal(matchFixture, response)).To(Succeed())

					noMatchResponse = &clinics.MatchClinicAndPatientResponse{
						Body: nil,
						HTTPResponse: &http.Response{
							StatusCode: http.StatusOK,
						},
						JSON200: response,
					}

					// Check if match exists
					clinicClient.EXPECT().
						MatchClinicAndPatientWithResponse(gomock.Any(), gomock.Any(), gomock.Any()).
						Return(noMatchResponse, nil).Times(2)

					// Check create account
					clinicClient.EXPECT().
						MatchClinicAndPatientWithResponse(gomock.Any(), gomock.Any(), gomock.Any()).
						Return(matchResponse, nil).Times(1)
				})

				It("creates the account, send results, flowsheet and notes", func() {
					patient := (*matchResponse.JSON200.Patients)[0]
					clinicClient.EXPECT().CreatePatientAccountWithResponse(
						gomock.Any(),
						*matchResponse.JSON200.Clinic.Id,
						testRedox.MatchArg(func(body clinics.CreatePatientAccountJSONRequestBody) bool {
							if body.Mrn == nil || *body.Mrn != "0000000001" {
								return false
							}
							if body.FullName != "Timothy Bixby" {
								return false
							}
							if body.Email == nil || *body.Email != "timothy@bixby.com" {
								return false
							}
							if body.BirthDate.String() != "2008-01-06" {
								return false
							}
							return true
						}),
					).Return(&clinics.CreatePatientAccountResponse{
						HTTPResponse: &http.Response{
							StatusCode: http.StatusOK,
						},
						JSON200: &patient,
					}, nil)

					Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
					Expect(redoxClient.Sent).To(HaveLen(3))

					var results models.NewResults
					var notes redox.Notes
					var flowsheet models.NewFlowsheet

					for _, payload := range redoxClient.Sent {
						switch payload.(type) {
						case models.NewResults:
							results = payload.(models.NewResults)
						case redox.Notes:
							notes = payload.(redox.Notes)
						case models.NewFlowsheet:
							flowsheet = payload.(models.NewFlowsheet)
						}
					}

					Expect(results).To(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Results"),
							"EventType": Equal("New"),
						}),
					}))

					Expect(flowsheet).To(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Flowsheet"),
							"EventType": Equal("New"),
						}),
					}))

					Expect(notes).To(PointTo(MatchFields(IgnoreExtras, Fields{
						"Meta": MatchFields(IgnoreExtras, Fields{
							"DataModel": Equal("Notes"),
							"EventType": Equal("New"),
						}),
						"Note": MatchFields(IgnoreExtras, Fields{
							"FileContents": PointTo(Not(BeEmpty())),
						}),
					})))

					Expect(redoxClient.Uploaded).To(BeEmpty())
				})
			})
		})

		Context("with account creation order", func() {
			var order models.NewOrder
			var envelope models.MessageEnvelope
			var matchResponse *clinics.MatchClinicAndPatientResponse

			BeforeEach(func() {
				orderFixture, err := test.LoadFixture("test/fixtures/accountcreationorder.json")
				Expect(err).ToNot(HaveOccurred())
				Expect(json.Unmarshal(orderFixture, &order)).To(Succeed())

				message := bson.Raw{}
				Expect(bson.UnmarshalExtJSON(orderFixture, true, &message)).To(Succeed())

				envelope = models.MessageEnvelope{
					Id:      primitive.NewObjectID(),
					Meta:    order.Meta,
					Message: message,
				}
				response := &clinics.EhrMatchResponseV1{}
				matchFixture, err := test.LoadFixture("test/fixtures/accountcreationmatchresponse.json")
				Expect(err).ToNot(HaveOccurred())
				Expect(json.Unmarshal(matchFixture, response)).To(Succeed())

				matchResponse = &clinics.MatchClinicAndPatientResponse{
					Body: nil,
					HTTPResponse: &http.Response{
						StatusCode: http.StatusOK,
					},
					JSON200: response,
				}

				clinicClient.EXPECT().
					MatchClinicAndPatientWithResponse(gomock.Any(), gomock.Any(), gomock.Any()).
					Return(matchResponse, nil)

				clinicClient.EXPECT().
					GetClinicWithResponse(gomock.Any(), *matchResponse.JSON200.Clinic.Id).
					Return(&clinics.GetClinicResponse{
						Body: nil,
						HTTPResponse: &http.Response{
							StatusCode: http.StatusOK,
						},
						JSON200: &matchResponse.JSON200.Clinic,
					}, nil).AnyTimes()
			})

			It("creates the patient in the clinic service", func() {
				patientBody := testRedox.MatchArg(func(body clinics.CreatePatientAccountJSONRequestBody) bool {
					return testRedox.PatientHasTags(body.Tags, []string{"1", "2"}) // The tag ids defined in the match fixture
				})

				clinicClient.EXPECT().
					CreatePatientAccountWithResponse(gomock.Any(), gomock.Any(), patientBody).
					Return(&clinics.CreatePatientAccountResponse{
						Body: nil,
						HTTPResponse: &http.Response{
							StatusCode: http.StatusOK,
						},
						JSON200: &clinics.PatientV1{},
					}, nil)
				Expect(processor.ProcessOrder(context.Background(), envelope, order)).To(Succeed())
			})
		})
	})

	Describe("GetReportDetail", func() {
		var patient clinics.PatientV1
		var clinic clinics.ClinicV1
		var reportingPeriod *report.PeriodBounds
		BeforeEach(func() {
			response := &clinics.EhrMatchResponseV1{}
			matchFixture, err := test.LoadFixture("test/fixtures/subscriptionmatchresponse_custodial.json")
			Expect(err).ToNot(HaveOccurred())
			Expect(json.Unmarshal(matchFixture, response)).To(Succeed())
			clinic = response.Clinic
			Expect(*response.Patients).ToNot(BeEmpty())
			patient = (*response.Patients)[0]
			reportingPeriod = report.GetReportingPeriodBounds(patient, 14*24*time.Hour)
			Expect(reportingPeriod).ToNot(BeNil())
		})

		Describe("non-empty params", func() {
			It("adds params according to fixture", func() {
				expected := report.ReportDetail{
					Reports:   []string{"all"},
					BgUnits:   "mmol/L",
					StartDate: "2023-04-11T00:57:11Z",
					EndDate:   "2023-04-25T00:57:11Z",
				}
				detail := redox.GetReportDetail([]string{"all"}, patient, clinic, reportingPeriod, "")
				Expect(detail).To(Equal(expected))
			})

			It("adds timezone param if not empty", func() {
				timezone := clinics.ClinicTimezoneV1("America/New_York")
				clinic.Timezone = &timezone
				expected := report.ReportDetail{
					Reports:      []string{"all"},
					BgUnits:      "mmol/L",
					StartDate:    "2023-04-11T00:57:11Z",
					EndDate:      "2023-04-25T00:57:11Z",
					TimezoneName: "America/New_York",
				}
				detail := redox.GetReportDetail([]string{"all"}, patient, clinic, reportingPeriod, "")
				Expect(detail).To(Equal(expected))
			})

			Describe("glycemic ranges", func() {
				It("type preset", func() {
					patient.GlycemicRanges = &clinics.GlycemicRangesV1{
						Custom: clinics.GlycemicRangesCustomV1{
							Name:       "",
							Thresholds: []clinics.GlycemicRangesThresholdV1{},
						},
						Preset: clinics.ADAStandard,
						Type:   clinics.Preset,
					}
					expected := report.ReportDetail{
						Reports:              []string{"all"},
						BgUnits:              "mmol/L",
						StartDate:            "2023-04-11T00:57:11Z",
						EndDate:              "2023-04-25T00:57:11Z",
						GlycemicRangesType:   "preset",
						GlycemicRangesPreset: "adaStandard",
					}
					detail := redox.GetReportDetail([]string{"all"}, patient, clinic, reportingPeriod, "")
					Expect(detail).To(Equal(expected))
				})

				It("type custom", func() {
					patient.GlycemicRanges = &clinics.GlycemicRangesV1{
						Custom: clinics.GlycemicRangesCustomV1{
							Name: "My Custom Ranges",
							Thresholds: []clinics.GlycemicRangesThresholdV1{
								{
									Inclusive: false,
									Name:      "Threshold One",
									UpperBound: clinics.GlycemicRangesThresholdUpperBoundV1{
										Units: "mmol/L",
										Value: 6.38,
									},
								},
								{
									Inclusive: true,
									Name:      "Threshold Two",
									UpperBound: clinics.GlycemicRangesThresholdUpperBoundV1{
										Units: "mmol/L",
										Value: 7.700000,
									},
								},
							},
						},
						Type: clinics.Custom,
					}
					expected := report.ReportDetail{
						Reports:                  []string{"all"},
						BgUnits:                  "mmol/L",
						StartDate:                "2023-04-11T00:57:11Z",
						EndDate:                  "2023-04-25T00:57:11Z",
						GlycemicRangesType:       "custom",
						GlycemicRangesThresholds: "name,My Custom Ranges,upperBound.value,6.380000,upperBound.units,mmol/L,inclusive,false,name,My Custom Ranges,upperBound.value,7.700000,upperBound.units,mmol/L,inclusive,true",
					}
					detail := redox.GetReportDetail([]string{"all"}, patient, clinic, reportingPeriod, "")
					Expect(detail).To(Equal(expected))
				})
			})

			It("adds the clinic's current names for the patient's tags and sites, dropping stale ones", func() {
				patient.Tags = &[]string{"2", "3"}
				clinic.Sites = []clinics.SiteV1{{Id: "s1", Name: "North"}, {Id: "s2", Name: "South"}}
				patient.Sites = []clinics.SiteV1{{Id: "s2", Name: "Old South"}, {Id: "s3", Name: "East"}}
				detail := redox.GetReportDetail([]string{"all"}, patient, clinic, reportingPeriod, "")
				Expect(detail.PatientTags).To(Equal([]string{"ADULT"}))
				Expect(detail.Sites).To(Equal([]string{"South"}))
			})

			It("adds a saved site change type", func() {
				detail := redox.GetReportDetail([]string{"all"}, patient, clinic, reportingPeriod, "tubingPrime")
				Expect(detail.SiteChangeSource).To(Equal("tubingPrime"))
			})

			It("ignores an unknown site change type", func() {
				detail := redox.GetReportDetail([]string{"all"}, patient, clinic, reportingPeriod, "junk")
				Expect(detail.SiteChangeSource).To(BeEmpty())
			})
		})
	})

	Describe("SendSummaryAndReport", func() {
		var generator *testRedox.ReportGenerator
		var seagull *testRedox.Seagull
		var params redox.SummaryAndReportParameters

		BeforeEach(func() {
			generator = &testRedox.ReportGenerator{}
			seagull = &testRedox.Seagull{}
			processor = redox.NewNewOrderProcessor(clinicClient, redoxClient, generator, shoreline.NewMock("test"), seagull, zap.NewNop().Sugar())

			params = redox.SummaryAndReportParameters{}
			orderFixture, err := test.LoadFixture("test/fixtures/subscriptionorder.json")
			Expect(err).ToNot(HaveOccurred())
			Expect(json.Unmarshal(orderFixture, &params.Order)).To(Succeed())
			matchFixture, err := test.LoadFixture("test/fixtures/subscriptionmatchresponse.json")
			Expect(err).ToNot(HaveOccurred())
			Expect(json.Unmarshal(matchFixture, &params.Match)).To(Succeed())
		})

		It("sends the patient's saved site change type to the report", func() {
			seagull.Settings = `{"siteChangeSource":"tubingPrime"}`
			Expect(processor.SendSummaryAndReport(context.Background(), params)).To(Succeed())
			Expect(generator.Parameters).To(HaveLen(1))
			Expect(generator.Parameters[0].ReportDetail.SiteChangeSource).To(Equal("tubingPrime"))
		})

		It("sends the report without a site change type when the settings can't be read", func() {
			seagull.Err = errors.New("seagull error")
			Expect(processor.SendSummaryAndReport(context.Background(), params)).To(Succeed())
			Expect(generator.Parameters).To(HaveLen(1))
			Expect(generator.Parameters[0].ReportDetail.SiteChangeSource).To(BeEmpty())
		})

		It("sends the report without a site change type when the settings read outlasts the timeout", func() {
			DeferCleanup(redox.SetUserSettingsTimeout(50 * time.Millisecond))
			seagull.Settings = `{"siteChangeSource":"tubingPrime"}`
			seagull.Block = make(chan struct{})
			DeferCleanup(func() { close(seagull.Block) })
			Expect(processor.SendSummaryAndReport(context.Background(), params)).To(Succeed())
			Expect(generator.Parameters).To(HaveLen(1))
			Expect(generator.Parameters[0].ReportDetail.SiteChangeSource).To(BeEmpty())
		})
	})

	Describe("GetEmailAddressFromOrder", func() {
		var order models.NewOrder

		BeforeEach(func() {
			orderFixture, err := test.LoadFixture("test/fixtures/accountcreationorder.json")
			Expect(err).ToNot(HaveOccurred())
			Expect(json.Unmarshal(orderFixture, &order)).To(Succeed())
		})

		It("returns the patient email address if the patient is over 13", func() {
			email, err := redox.GetEmailAddressFromOrder(order)
			Expect(err).ToNot(HaveOccurred())
			Expect(email).ToNot(BeNil())
			Expect(email).To(PointTo(Equal("tim@test.com")))
		})

		It("returns the guarantor email address if the patient is under 13", func() {
			almostThirteenYearsAgo := time.Now().AddDate(-12, 11, 13).Format("2006-01-02")
			order.Patient.Demographics.DOB = &almostThirteenYearsAgo

			email, err := redox.GetEmailAddressFromOrder(order)
			Expect(err).ToNot(HaveOccurred())
			Expect(email).ToNot(BeNil())
			Expect(email).To(PointTo(Equal("kent@test.com")))
		})
	})

	Describe("GetFullNameFromOrder", func() {
		var order models.NewOrder

		BeforeEach(func() {
			orderFixture, err := test.LoadFixture("test/fixtures/accountcreationorder.json")
			Expect(err).ToNot(HaveOccurred())
			Expect(json.Unmarshal(orderFixture, &order)).To(Succeed())
		})

		It("returns the concatenated first and last names", func() {
			name, err := redox.GetFullNameFromOrder(order)
			Expect(err).ToNot(HaveOccurred())
			Expect(name).ToNot(BeNil())
			Expect(name).To(Equal("Timothy Bixby"))
		})
	})

	Describe("GetBirthDateFromOrder", func() {
		var order models.NewOrder

		BeforeEach(func() {
			orderFixture, err := test.LoadFixture("test/fixtures/accountcreationorder.json")
			Expect(err).ToNot(HaveOccurred())
			Expect(json.Unmarshal(orderFixture, &order)).To(Succeed())
		})

		It("returns the date of birth of the patient", func() {
			dob, err := redox.GetBirthDateFromOrder(order)
			Expect(err).ToNot(HaveOccurred())
			Expect(dob.Format("2006-01-02")).To(Equal("2008-01-06"))
		})
	})

	Describe("GetMrnFromOrder", func() {
		var order models.NewOrder

		BeforeEach(func() {
			orderFixture, err := test.LoadFixture("test/fixtures/accountcreationorder.json")
			Expect(err).ToNot(HaveOccurred())
			Expect(json.Unmarshal(orderFixture, &order)).To(Succeed())
		})

		It("returns the mrn of the patient", func() {
			mrn, err := redox.GetMrnFromOrder(order, "mrn")
			Expect(err).ToNot(HaveOccurred())
			Expect(mrn).ToNot(BeNil())
			Expect(mrn).To(PointTo(Equal("0000000001")))
		})
	})
})
