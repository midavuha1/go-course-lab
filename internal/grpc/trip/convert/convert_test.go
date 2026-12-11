package convert_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
	tripv1 "github.com/midavuha1/go-course-lab/internal/generated/trip/v1"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/convert"
)

func TestCreateInput(t *testing.T) {
	userID := uuid.New()
	driverID := uuid.New()
	req := &tripv1.CreateTripRequest{
		UserId: userID.String(), DriverId: driverID.String(),
		StartPoint: &tripv1.Coordinates{Latitude: 59.9, Longitude: 30.3},
		EndPoint:   &tripv1.Coordinates{Latitude: 59.93, Longitude: 30.36}, Price: 1450,
	}
	got, err := convert.CreateInput(req)
	if err != nil {
		t.Fatalf("CreateInput: %v", err)
	}
	if got.UserID != userID || got.DriverID != driverID || got.Start.Latitude != 59.9 || got.End.Longitude != 30.36 || got.Price != 1450 {
		t.Fatalf("unexpected input: %+v", got)
	}
}

func TestCreateInput_Validation(t *testing.T) {
	valid := func() *tripv1.CreateTripRequest {
		return &tripv1.CreateTripRequest{
			UserId: uuid.NewString(), DriverId: uuid.NewString(),
			StartPoint: &tripv1.Coordinates{}, EndPoint: &tripv1.Coordinates{},
		}
	}
	tests := []struct {
		name  string
		req   *tripv1.CreateTripRequest
		field string
	}{
		{name: "nil request", req: nil, field: "request"},
		{name: "user id", req: func() *tripv1.CreateTripRequest { r := valid(); r.UserId = "bad"; return r }(), field: "user_id"},
		{name: "driver id", req: func() *tripv1.CreateTripRequest { r := valid(); r.DriverId = "bad"; return r }(), field: "driver_id"},
		{name: "start point", req: func() *tripv1.CreateTripRequest { r := valid(); r.StartPoint = nil; return r }(), field: "start_point"},
		{name: "end point", req: func() *tripv1.CreateTripRequest { r := valid(); r.EndPoint = nil; return r }(), field: "end_point"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := convert.CreateInput(tt.req)
			var validation *domain.ValidationError
			if !errors.As(err, &validation) || validation.Field != tt.field {
				t.Fatalf("err = %v, want ValidationError field %s", err, tt.field)
			}
		})
	}
}

func TestTripID(t *testing.T) {
	id := uuid.New()
	got, err := convert.TripID(id.String())
	if err != nil || got != id {
		t.Fatalf("got %s, err %v; want %s", got, err, id)
	}
	if _, err := convert.TripID("bad"); err == nil {
		t.Fatal("invalid UUID must fail")
	}
}

func TestPoints(t *testing.T) {
	if got := convert.PointFromProto(nil); got != (domain.Point{}) {
		t.Fatalf("nil point = %+v, want zero", got)
	}
	want := domain.Point{Latitude: 59.9, Longitude: 30.3}
	if got := convert.PointFromProto(convert.PointToProto(want)); got != want {
		t.Fatalf("round trip = %+v, want %+v", got, want)
	}
}

func TestTimeToProto(t *testing.T) {
	if got := convert.TimeToProto(time.Time{}); got != nil {
		t.Fatalf("zero time = %v, want nil", got)
	}
	want := time.Now().UTC().Truncate(time.Microsecond)
	got := convert.TimeToProto(want)
	if got == nil || !got.AsTime().Equal(want) {
		t.Fatalf("time = %v, want %v", got, want)
	}
	if err := got.CheckValid(); err != nil {
		t.Fatalf("timestamp invalid: %v", err)
	}
}

func TestStatus(t *testing.T) {
	for _, status := range []domain.Status{domain.StatusActive, domain.StatusCompleted} {
		if got := convert.StatusFromProto(convert.StatusToProto(status)); got != status {
			t.Fatalf("round trip = %q, want %q", got, status)
		}
	}
	if got := convert.StatusToProto(domain.Status("unknown")); got != tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED {
		t.Fatalf("unknown domain status = %s", got)
	}
	if got := convert.StatusFromProto(tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED); got != domain.Status("") {
		t.Fatalf("unspecified proto status = %q", got)
	}
}

func TestTripToProto_NilAndZeroTimes(t *testing.T) {
	tr := domain.Trip{ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(), Status: domain.StatusActive}
	got := convert.TripToProto(tr)
	if got.GetStartedAt() != nil || got.GetFinishedAt() != nil || got.GetLastPositionAt() != nil {
		t.Fatalf("zero and nil times must be nil: %v", got)
	}
	zero := time.Time{}
	got = convert.TripToProto(domain.Trip{ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(), FinishedAt: &zero, LastPositionAt: &zero})
	if got.GetFinishedAt() != nil || got.GetLastPositionAt() != nil {
		t.Fatalf("zero optional times must be nil: %v", got)
	}
}

func TestTripToProto_AllFields(t *testing.T) {
	started := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	finished := started.Add(30 * time.Minute)
	lastPosition := started.Add(10 * time.Minute)
	tr := domain.Trip{
		ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(),
		Start: domain.Point{Latitude: 1, Longitude: 2}, End: domain.Point{Latitude: 3, Longitude: 4},
		Price: 1450, Status: domain.StatusCompleted, StartedAt: started, FinishedAt: &finished, LastPositionAt: &lastPosition,
	}
	got := convert.TripToProto(tr)
	if got.GetId() != tr.ID.String() || got.GetUserId() != tr.UserID.String() || got.GetDriverId() != tr.DriverID.String() ||
		got.GetStartPoint().GetLatitude() != 1 || got.GetEndPoint().GetLongitude() != 4 || got.GetPrice() != 1450 ||
		got.GetStatus() != tripv1.TripStatus_TRIP_STATUS_COMPLETED || !got.GetStartedAt().AsTime().Equal(started) ||
		!got.GetFinishedAt().AsTime().Equal(finished) || !got.GetLastPositionAt().AsTime().Equal(lastPosition) {
		t.Fatalf("unexpected trip: %v", got)
	}
}

func TestPositionsToProto(t *testing.T) {
	if got := convert.PositionsToProto(nil); got == nil || len(got.GetPositions()) != 0 {
		t.Fatalf("nil positions = %v, want empty response", got)
	}
	pos := domain.Position{ID: 7, TripID: uuid.New(), Point: domain.Point{Latitude: 1, Longitude: 2}}
	got := convert.PositionToProto(pos)
	if got.GetId() != 7 || got.GetTripId() != pos.TripID.String() || got.GetRecordedAt() != nil {
		t.Fatalf("unexpected position: %v", got)
	}
	pos.RecordedAt = time.Now().UTC()
	got = convert.PositionToProto(pos)
	if got.GetRecordedAt() == nil || !timestamppb.New(pos.RecordedAt).AsTime().Equal(got.GetRecordedAt().AsTime()) {
		t.Fatalf("recorded_at not converted: %v", got)
	}
}
