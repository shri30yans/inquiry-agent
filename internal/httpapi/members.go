package httpapi

import "net/http"

type workspaceMember struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Role        string `json:"role"`
}

func (s *Server) members(w http.ResponseWriter, r *http.Request, org string) {
	members, err := s.listMembers(r, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, members)
}
