package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type TrackingRequest struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type TrackingMessage struct {
	RouteID   string    `json:"route_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	CreatedAt time.Time `json:"created_at"`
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

		message := TrackingMessage{
			RouteID:   routeID,
			Latitude:  payload.Latitude,
			Longitude: payload.Longitude,
			CreatedAt: time.Now().UTC(),
		}

		if err := publisher.PublishTracking(r.Context(), message); err != nil {
			http.Error(w, "failed to publish tracking data", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
	}
}
