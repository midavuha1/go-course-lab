package createcommand_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/model"
	"github.com/midavuha1/go-course-lab/internal/usecase/trip/createcommand"
)

func validInput() model.CreateTripInput {
	return model.CreateTripInput{
		UserID: uuid.New(), DriverID: uuid.New(),
		Start: domain.Point{Latitude: 59.9, Longitude: 30.3},
		End:   domain.Point{Latitude: 59.93, Longitude: 30.36}, Price: 1450,
	}
}

func runInTx(tx *MocktxManager) {
	tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
		return fn(ctx)
	})
}

func TestUsecase_Create_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMocktripRepository(ctrl)
	tx := NewMocktxManager(ctrl)
	commandID := uuid.New()
	runInTx(tx)
	repo.EXPECT().CommandExists(gomock.Any(), commandID).Return(false, nil)
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
	repo.EXPECT().AddStatusHistory(gomock.Any(), gomock.Any(), nil, domain.StatusActive, domain.ReasonCreated).Return(nil)
	repo.EXPECT().InsertProcessedCommand(gomock.Any(), commandID, gomock.Any()).Return(true, nil)

	created, err := createcommand.New(repo, tx).Create(context.Background(), commandID, validInput())
	if err != nil || !created {
		t.Fatalf("created = %v, err = %v; want true, nil", created, err)
	}
}

func TestUsecase_Create_Duplicate(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMocktripRepository(ctrl)
	tx := NewMocktxManager(ctrl)
	commandID := uuid.New()
	runInTx(tx)
	repo.EXPECT().CommandExists(gomock.Any(), commandID).Return(true, nil)

	created, err := createcommand.New(repo, tx).Create(context.Background(), commandID, validInput())
	if err != nil || created {
		t.Fatalf("created = %v, err = %v; want false, nil", created, err)
	}
}

func TestUsecase_Create_ConcurrentDuplicate(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMocktripRepository(ctrl)
	tx := NewMocktxManager(ctrl)
	commandID := uuid.New()
	runInTx(tx)
	repo.EXPECT().CommandExists(gomock.Any(), commandID).Return(false, nil)
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
	repo.EXPECT().AddStatusHistory(gomock.Any(), gomock.Any(), nil, domain.StatusActive, domain.ReasonCreated).Return(nil)
	repo.EXPECT().InsertProcessedCommand(gomock.Any(), commandID, gomock.Any()).Return(false, nil)

	created, err := createcommand.New(repo, tx).Create(context.Background(), commandID, validInput())
	if err != nil || created {
		t.Fatalf("created = %v, err = %v; want false, nil", created, err)
	}
}

func TestUsecase_Create_DriverBusy(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMocktripRepository(ctrl)
	tx := NewMocktxManager(ctrl)
	commandID := uuid.New()
	runInTx(tx)
	repo.EXPECT().CommandExists(gomock.Any(), commandID).Return(false, nil)
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrDriverBusy)

	created, err := createcommand.New(repo, tx).Create(context.Background(), commandID, validInput())
	if created || !errors.Is(err, domain.ErrDriverBusy) {
		t.Fatalf("created = %v, err = %v; want false, ErrDriverBusy", created, err)
	}
}

func TestUsecase_Create_CommandCheckFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMocktripRepository(ctrl)
	tx := NewMocktxManager(ctrl)
	commandID := uuid.New()
	wantErr := errors.New("database unavailable")
	runInTx(tx)
	repo.EXPECT().CommandExists(gomock.Any(), commandID).Return(false, wantErr)

	created, err := createcommand.New(repo, tx).Create(context.Background(), commandID, validInput())
	if created || !errors.Is(err, wantErr) {
		t.Fatalf("created = %v, err = %v; want false, database error", created, err)
	}
}

func TestUsecase_Create_InvalidInput(t *testing.T) {
	ctrl := gomock.NewController(t)
	in := validInput()
	in.Price = -1
	created, err := createcommand.New(NewMocktripRepository(ctrl), NewMocktxManager(ctrl)).Create(context.Background(), uuid.New(), in)
	var validation *domain.ValidationError
	if created || !errors.As(err, &validation) || validation.Field != "price" {
		t.Fatalf("created = %v, err = %v; want price validation error", created, err)
	}
}
