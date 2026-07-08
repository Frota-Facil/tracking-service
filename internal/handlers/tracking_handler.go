package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type TrackingRequest struct {
	XCoordinate float64   `json:"xCoordinate"`
	YCoordinate float64   `json:"yCoordinate"`
	CreatedAt   time.Time `json:"created_at"`
}

type TrackingMessage struct {
	RouteID     string    `json:"route_id"`
	XCoordinate float64   `json:"xCoordinate"`
	YCoordinate float64   `json:"yCoordinate"`
	CreatedAt   time.Time `json:"created_at"`
}

type TrackingPublisher interface {
	PublishTracking(context.Context, TrackingMessage) error
}

func CreateTracking(publisher TrackingPublisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routeID := r.PathValue("routeId")
		if routeID == "" {
			http.Error(w, "routeId is required", http.StatusBadRequest)
			return
		}

		var payload TrackingRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}

		createdAt := payload.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now().UTC()
		}

		message := TrackingMessage{
			RouteID:     routeID,
			XCoordinate: payload.XCoordinate,
			YCoordinate: payload.YCoordinate,
			CreatedAt:   createdAt,
		}

		if err := publisher.PublishTracking(r.Context(), message); err != nil {
			http.Error(w, "failed to publish tracking data", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
	}
}
