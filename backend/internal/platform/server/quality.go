package server

import "net/http"

// ── Quality module — rules ──

func (s *Server) handleListQualityRules(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleListQualityRules(w, r)
}

func (s *Server) handleCreateQualityRule(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleCreateQualityRule(w, r)
}

func (s *Server) handleUpdateQualityRuleStatus(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleUpdateQualityRuleStatus(w, r)
}

func (s *Server) handleListQualityRuleTemplates(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleListQualityRuleTemplates(w, r)
}

// ── Quality module — check ──

func (s *Server) handleListQualityCheckBatches(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleListQualityCheckBatches(w, r)
}

func (s *Server) handleCreateQualityCheckBatch(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleCreateQualityCheckBatch(w, r)
}

func (s *Server) handleListQualityCheckIssues(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleListQualityCheckIssues(w, r)
}

func (s *Server) handleUpdateQualityIssueStatus(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleUpdateQualityIssueStatus(w, r)
}

// ── Quality module — monitor ──

func (s *Server) handleQualityMonitorOverview(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleQualityMonitorOverview(w, r)
}

func (s *Server) handleQualityMonitorTrends(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleQualityMonitorTrends(w, r)
}

func (s *Server) handleListQualityMonitorAlerts(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleListQualityMonitorAlerts(w, r)
}

func (s *Server) handleQualityMonitorRuleHealth(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleQualityMonitorRuleHealth(w, r)
}

func (s *Server) handleUpdateQualityMonitorAlertStatus(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleUpdateQualityMonitorAlertStatus(w, r)
}

// ── Quality module — report ──

func (s *Server) handleQualityReportOverview(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleQualityReportOverview(w, r)
}

func (s *Server) handleQualityReportTrends(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleQualityReportTrends(w, r)
}

func (s *Server) handleQualityReportDomains(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleQualityReportDomains(w, r)
}

func (s *Server) handleQualityReportIssues(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleQualityReportIssues(w, r)
}

func (s *Server) handleQualityReportRemediation(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleQualityReportRemediation(w, r)
}

func (s *Server) handleListQualityReports(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleListQualityReports(w, r)
}

func (s *Server) handleGetQualityReport(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleGetQualityReport(w, r)
}

func (s *Server) handleCreateQualityReport(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleCreateQualityReport(w, r)
}

func (s *Server) handleExportQualityReport(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleExportQualityReport(w, r)
}

// ── Quality module — metrics ──

func (s *Server) handleListQualityMetrics(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleListQualityMetrics(w, r)
}

func (s *Server) handleCreateQualityMetric(w http.ResponseWriter, r *http.Request) {
	s.quality.HandleCreateQualityMetric(w, r)
}
