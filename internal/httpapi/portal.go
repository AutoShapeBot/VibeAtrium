package httpapi

import (
	"net/http"

	"github.com/AutoShapeBot/VibeAtrium/internal/audit"
	"github.com/AutoShapeBot/VibeAtrium/internal/catalog"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

// auditEntry builds an audit.Entry from a request for anonymous/system-ish events.
func auditEntry(action, targetType, targetID string, detail map[string]any, r *http.Request) audit.Entry {
	return audit.Entry{ActorType: "anonymous", Action: action, TargetType: targetType, TargetID: targetID, Detail: detail, IP: clientIP(r), TraceID: platform.TraceID(r.Context())}
}

func auditEntryWithActor(action, actorType, actorID, targetID string, detail map[string]any, r *http.Request) audit.Entry {
	return audit.Entry{ActorType: actorType, ActorID: actorID, Action: action, TargetType: "user", TargetID: targetID, Detail: detail, IP: clientIP(r), TraceID: platform.TraceID(r.Context())}
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	q := r.URL.Query().Get("q")
	category := r.URL.Query().Get("category")
	b, err := s.portal.Board(r.Context(), u, q, category)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, b)
}

func (s *Server) handlePortalApp(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	app, err := s.portal.GetVisibleApp(r.Context(), u, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, app)
}

func (s *Server) handleLaunch(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	url, err := s.portal.Launch(r.Context(), u, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"redirectUrl": url})
}

// appVisibleToActor checks read access for application detail endpoints.
func (s *Server) appReadable(app *catalog.Application, r *http.Request) bool {
	u := platform.UserFrom(r.Context())
	if u == nil {
		return false
	}
	return s.catalog.CanManage(u, app)
}
