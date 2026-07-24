package server

import "net/http"

// ── Security module — level ──

func (s *Server) handleSecurityLevelOverview(w http.ResponseWriter, r *http.Request) {
	s.security.HandleSecurityLevelOverview(w, r)
}

func (s *Server) handleSecurityLevelDistribution(w http.ResponseWriter, r *http.Request) {
	s.security.HandleSecurityLevelDistribution(w, r)
}

func (s *Server) handleListSecurityLevelRules(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListSecurityLevelRules(w, r)
}

func (s *Server) handleListSecurityLevelAssets(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListSecurityLevelAssets(w, r)
}

func (s *Server) handleListSecurityLevelReviews(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListSecurityLevelReviews(w, r)
}

func (s *Server) handleUpdateSecurityLevelReviewStatus(w http.ResponseWriter, r *http.Request) {
	s.security.HandleUpdateSecurityLevelReviewStatus(w, r)
}

func (s *Server) handleGetSecurityLevelRule(w http.ResponseWriter, r *http.Request) {
	s.security.HandleGetSecurityLevelRule(w, r)
}

func (s *Server) handleCreateSecurityLevelRule(w http.ResponseWriter, r *http.Request) {
	s.security.HandleCreateSecurityLevelRule(w, r)
}

func (s *Server) handleDeleteSecurityLevelRule(w http.ResponseWriter, r *http.Request) {
	s.security.HandleDeleteSecurityLevelRule(w, r)
}

// ── Security module — sensitive scan ──

func (s *Server) handleSensitiveScanOverview(w http.ResponseWriter, r *http.Request) {
	s.security.HandleSensitiveScanOverview(w, r)
}

func (s *Server) handleListSensitiveScanTasks(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListSensitiveScanTasks(w, r)
}

func (s *Server) handleListSensitiveScanRules(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListSensitiveScanRules(w, r)
}

func (s *Server) handleListSensitiveScanFindings(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListSensitiveScanFindings(w, r)
}

func (s *Server) handleCreateSensitiveScanTask(w http.ResponseWriter, r *http.Request) {
	s.security.HandleCreateSensitiveScanTask(w, r)
}

func (s *Server) handleUpdateSensitiveFindingStatus(w http.ResponseWriter, r *http.Request) {
	s.security.HandleUpdateSensitiveFindingStatus(w, r)
}

// ── Security module — data mask ──

func (s *Server) handleDataMaskOverview(w http.ResponseWriter, r *http.Request) {
	s.security.HandleDataMaskOverview(w, r)
}

func (s *Server) handleListDataMaskPolicies(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListDataMaskPolicies(w, r)
}

func (s *Server) handleListDataMaskRules(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListDataMaskRules(w, r)
}

func (s *Server) handleListDataMaskValidations(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListDataMaskValidations(w, r)
}

func (s *Server) handleUpdateDataMaskPolicyStatus(w http.ResponseWriter, r *http.Request) {
	s.security.HandleUpdateDataMaskPolicyStatus(w, r)
}

func (s *Server) handleCreateDataMaskPolicy(w http.ResponseWriter, r *http.Request) {
	s.security.HandleCreateDataMaskPolicy(w, r)
}

func (s *Server) handleUpdateDataMaskPolicy(w http.ResponseWriter, r *http.Request) {
	s.security.HandleUpdateDataMaskPolicy(w, r)
}

// ── Security module — access control ──

func (s *Server) handleAccessControlOverview(w http.ResponseWriter, r *http.Request) {
	s.security.HandleAccessControlOverview(w, r)
}

func (s *Server) handleListAccessPolicies(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListAccessPolicies(w, r)
}

func (s *Server) handleListAccessApplications(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListAccessApplications(w, r)
}

func (s *Server) handleListAccessGrants(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListAccessGrants(w, r)
}

func (s *Server) handleListAccessRisks(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListAccessRisks(w, r)
}

func (s *Server) handleProcessAccessApplication(w http.ResponseWriter, r *http.Request) {
	s.security.HandleProcessAccessApplication(w, r)
}

func (s *Server) handleRevokeAccessGrant(w http.ResponseWriter, r *http.Request) {
	s.security.HandleRevokeAccessGrant(w, r)
}

// ── Security module — audit log ──

func (s *Server) handleAuditLogOverview(w http.ResponseWriter, r *http.Request) {
	s.security.HandleAuditLogOverview(w, r)
}

func (s *Server) handleListAuditEvents(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListAuditEvents(w, r)
}

func (s *Server) handleListAuditRisks(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListAuditRisks(w, r)
}

func (s *Server) handleUpdateAuditRiskStatus(w http.ResponseWriter, r *http.Request) {
	s.security.HandleUpdateAuditRiskStatus(w, r)
}

func (s *Server) handleListAuditExports(w http.ResponseWriter, r *http.Request) {
	s.security.HandleListAuditExports(w, r)
}

func (s *Server) handleCreateAuditExport(w http.ResponseWriter, r *http.Request) {
	s.security.HandleCreateAuditExport(w, r)
}

func (s *Server) handleAuditRetentionPolicies(w http.ResponseWriter, r *http.Request) {
	s.security.HandleAuditRetentionPolicies(w, r)
}
