package save

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/http/domainerror"
	"github.com/midavuha1/go-course-lab/internal/http/respond"
)

const maxBodyBytes = 1 << 20

type Handler struct {
	uc     usecase
	logger *slog.Logger
}

func New(uc usecase, logger *slog.Logger) *Handler {
	return &Handler{uc: uc, logger: logger}
}

func (h *Handler) Handle(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		domainerror.Write(w, r, h.logger, &trip.ValidationError{Field: fieldBody, Reason: "cannot be read"})
		return
	}

	body, err := decode(raw)
	if err != nil {
		domainerror.Write(w, r, h.logger, err)
		return
	}

	pos, err := h.uc.Save(r.Context(), id,
		trip.Point{Latitude: body.Coordinates.Latitude, Longitude: body.Coordinates.Longitude},
		body.RecordedAt)
	if err != nil {
		domainerror.Write(w, r, h.logger, err)
		return
	}

	respond.JSON(w, http.StatusCreated, toAPI(pos))
}
