package server

import "net/http"

// ── Standard module — definitions ──
func (s *Server) handleListStandardDefinitions(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleListStandardDefinitions(w, r)
}
func (s *Server) handleCreateStandardDefinition(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleCreateStandardDefinition(w, r)
}
func (s *Server) handleUpdateStandardDefinition(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleUpdateStandardDefinition(w, r)
}
func (s *Server) handleOfflineStandardDefinition(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleOfflineStandardDefinition(w, r)
}
func (s *Server) handleImportStandardDefinitions(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleImportStandardDefinitions(w, r)
}
func (s *Server) handleGetStandardDefinition(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleGetStandardDefinition(w, r)
}

// ── Standard module — mappings ──
func (s *Server) handleListStandardMappings(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleListStandardMappings(w, r)
}
func (s *Server) handleCreateStandardMapping(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleCreateStandardMapping(w, r)
}
func (s *Server) handleUpdateStandardMappingStatus(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleUpdateStandardMappingStatus(w, r)
}
func (s *Server) handleRescanStandardMappings(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleRescanStandardMappings(w, r)
}
func (s *Server) handleGetStandardMapping(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleGetStandardMapping(w, r)
}

// ── Standard module — evaluations ──
func (s *Server) handleListStandardEvaluations(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleListStandardEvaluations(w, r)
}
func (s *Server) handleRunStandardEvaluation(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleRunStandardEvaluation(w, r)
}
func (s *Server) handleExportStandardEvaluation(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleExportStandardEvaluation(w, r)
}
func (s *Server) handleGetStandardEvaluation(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleGetStandardEvaluation(w, r)
}

// ── Standard module — codes ──
func (s *Server) handleListCodeSets(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleListCodeSets(w, r)
}
func (s *Server) handleCreateCodeSet(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleCreateCodeSet(w, r)
}
func (s *Server) handleUpdateCodeSet(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleUpdateCodeSet(w, r)
}
func (s *Server) handleDeleteCodeSet(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleDeleteCodeSet(w, r)
}
func (s *Server) handleCloneCodeSet(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleCloneCodeSet(w, r)
}
func (s *Server) handleImportCodeSets(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleImportCodeSets(w, r)
}

// ── Standard module — code values ──
func (s *Server) handleListCodeValues(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleListCodeValues(w, r)
}
func (s *Server) handleCreateCodeValue(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleCreateCodeValue(w, r)
}
func (s *Server) handleUpdateCodeValue(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleUpdateCodeValue(w, r)
}
func (s *Server) handleDeleteCodeValue(w http.ResponseWriter, r *http.Request) {
	s.standard.HandleDeleteCodeValue(w, r)
}
