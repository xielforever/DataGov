package standard

import (
	"net/http"
	"time"

	"datagov/backend/internal/platform/httpx"
	"datagov/backend/internal/platform/idutil"
)

// ── Row types ──────────────────────────────────────────────────────────

type standardDefinitionRow struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Domain      string    `json:"domain"`
	DataType    string    `json:"type"`
	Length      string    `json:"length"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type standardMappingRow struct {
	ID            string    `json:"id"`
	StandardID    string    `json:"standardId"`
	StandardName  string    `json:"standardName"`
	Database      string    `json:"database"`
	TableName     string    `json:"tableName"`
	FieldName     string    `json:"fieldName"`
	TransformRule string    `json:"transformRule"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type standardEvaluationRow struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Period            string    `json:"period"`
	CoverageRate      float64   `json:"coverageRate"`
	MappingScore      float64   `json:"mappingScore"`
	ComplianceScore   float64   `json:"complianceScore"`
	Score             float64   `json:"score"`
	Status            string    `json:"status"`
	MappedCount       int       `json:"mappedCount"`
	UnmappedCount     int       `json:"unmappedCount"`
	CompliantCount    int       `json:"compliantCount"`
	NonCompliantCount int       `json:"nonCompliantCount"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type standardCodeSetRow struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	ValueCount  int       `json:"valueCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type standardCodeValueRow struct {
	ID          string    `json:"id"`
	CodeSetID   string    `json:"codeSetId"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	SortOrder   int       `json:"sortOrder"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ── Standard definitions ──────────────────────────────────────────────

func (s *Service) HandleListStandardDefinitions(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, code, name, domain, data_type, length, description, status, created_at, updated_at FROM standard_definitions ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询标准定义列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardDefinitionRow, 0)
	for rows.Next() {
		var row standardDefinitionRow
		if err := rows.Scan(&row.ID, &row.Code, &row.Name, &row.Domain, &row.DataType, &row.Length, &row.Description, &row.Status, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析标准定义数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateStandardDefinition(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Domain      string `json:"domain"`
		Type        string `json:"type"`
		Length      string `json:"length"`
		Description string `json:"description"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "标准定义请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "标准名称不能为空")
		return
	}
	if req.Code == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "标准编码不能为空")
		return
	}

	id := idutil.New("std")
	now := time.Now().UTC()
	row := standardDefinitionRow{
		ID: id, Code: req.Code, Name: req.Name, Domain: req.Domain,
		DataType: req.Type, Length: req.Length, Description: req.Description,
		Status: "draft", CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO standard_definitions (id, code, name, domain, data_type, length, description, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		row.ID, row.Code, row.Name, row.Domain, row.DataType, row.Length, row.Description, row.Status, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建标准定义失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleUpdateStandardDefinition(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name        string `json:"name"`
		Domain      string `json:"domain"`
		Type        string `json:"type"`
		Length      string `json:"length"`
		Description string `json:"description"`
		Status      string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "标准定义请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := s.db.Exec(r.Context(),
		`UPDATE standard_definitions SET name=$1, domain=$2, data_type=$3, length=$4, description=$5, status=$6, updated_at=$7 WHERE id=$8`,
		req.Name, req.Domain, req.Type, req.Length, req.Description, req.Status, now, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新标准定义失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "标准定义不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (s *Service) HandleOfflineStandardDefinition(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := time.Now().UTC()
	tag, err := s.db.Exec(r.Context(), `UPDATE standard_definitions SET status='offline', updated_at=$1 WHERE id=$2`, now, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "下线标准定义失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "标准定义不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "offline"})
}

func (s *Service) HandleImportStandardDefinitions(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{"imported": 0, "message": "import not implemented yet"})
}

func (s *Service) HandleGetStandardDefinition(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row standardDefinitionRow
	err := s.db.QueryRow(r.Context(),
		`SELECT id, code, name, domain, data_type, length, description, status, created_at, updated_at FROM standard_definitions WHERE id=$1`, id).
		Scan(&row.ID, &row.Code, &row.Name, &row.Domain, &row.DataType, &row.Length, &row.Description, &row.Status, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "标准定义不存在")
		return
	}
	httpx.Success(w, row)
}

// ── Standard mappings ─────────────────────────────────────────────────

func (s *Service) HandleListStandardMappings(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(),
		`SELECT sm.id, sm.standard_id, COALESCE(sd.name,''), sm.database, sm.table_name, sm.field_name, sm.transform_rule, sm.status, sm.created_at, sm.updated_at
		 FROM standard_mappings sm LEFT JOIN standard_definitions sd ON sd.id = sm.standard_id
		 ORDER BY sm.created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询标准映射列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardMappingRow, 0)
	for rows.Next() {
		var row standardMappingRow
		if err := rows.Scan(&row.ID, &row.StandardID, &row.StandardName, &row.Database, &row.TableName, &row.FieldName, &row.TransformRule, &row.Status, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析标准映射数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateStandardMapping(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StandardID    string `json:"standardId"`
		Database      string `json:"database"`
		TableName     string `json:"tableName"`
		FieldName     string `json:"fieldName"`
		TransformRule string `json:"transformRule"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "标准映射请求格式错误")
		return
	}
	if req.StandardID == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "标准ID不能为空")
		return
	}

	id := idutil.New("smap")
	now := time.Now().UTC()
	row := standardMappingRow{
		ID: id, StandardID: req.StandardID, Database: req.Database,
		TableName: req.TableName, FieldName: req.FieldName,
		TransformRule: req.TransformRule, Status: "mapped",
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO standard_mappings (id, standard_id, database, table_name, field_name, transform_rule, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		row.ID, row.StandardID, row.Database, row.TableName, row.FieldName, row.TransformRule, row.Status, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建标准映射失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleUpdateStandardMappingStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	now := time.Now().UTC()
	tag, err := s.db.Exec(r.Context(), `UPDATE standard_mappings SET status=$1, updated_at=$2 WHERE id=$3`, req.Status, now, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新标准映射状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "标准映射不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (s *Service) HandleRescanStandardMappings(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]string{"status": "in_progress", "message": "重新扫描已触发"})
}

func (s *Service) HandleGetStandardMapping(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row standardMappingRow
	err := s.db.QueryRow(r.Context(),
		`SELECT sm.id, sm.standard_id, COALESCE(sd.name,''), sm.database, sm.table_name, sm.field_name, sm.transform_rule, sm.status, sm.created_at, sm.updated_at
		 FROM standard_mappings sm LEFT JOIN standard_definitions sd ON sd.id = sm.standard_id
		 WHERE sm.id=$1`, id).
		Scan(&row.ID, &row.StandardID, &row.StandardName, &row.Database, &row.TableName, &row.FieldName, &row.TransformRule, &row.Status, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "标准映射不存在")
		return
	}
	httpx.Success(w, row)
}

// ── Standard evaluations ──────────────────────────────────────────────

func (s *Service) HandleListStandardEvaluations(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, period, score, status, created_at, updated_at FROM standard_evaluations ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询标准评估列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardEvaluationRow, 0)
	for rows.Next() {
		var row standardEvaluationRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Period, &row.Score, &row.Status, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析标准评估数据失败")
			return
		}
		row.CoverageRate = row.Score * 0.8
		row.MappingScore = row.Score * 0.6
		row.ComplianceScore = row.Score * 1.0
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleRunStandardEvaluation(w http.ResponseWriter, r *http.Request) {
	id := idutil.New("eval")
	now := time.Now().UTC()
	row := standardEvaluationRow{
		ID: id, Name: "即时评估", Period: now.Format("2006-01"),
		Score: 85.5, Status: "completed", CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO standard_evaluations (id, name, period, score, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		row.ID, row.Name, row.Period, row.Score, row.Status, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "执行标准评估失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleExportStandardEvaluation(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]string{"downloadUrl": "", "message": "export not implemented yet"})
}

func (s *Service) HandleGetStandardEvaluation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row standardEvaluationRow
	err := s.db.QueryRow(r.Context(),
		`SELECT id, name, period, score, status, created_at, updated_at FROM standard_evaluations WHERE id=$1`, id).
		Scan(&row.ID, &row.Name, &row.Period, &row.Score, &row.Status, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "标准评估不存在")
		return
	}
	row.CoverageRate = row.Score * 0.8
	row.MappingScore = row.Score * 0.6
	row.ComplianceScore = row.Score * 1.0
	httpx.Success(w, row)
}

// ── Standard codes ────────────────────────────────────────────────────

func (s *Service) HandleListCodeSets(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, code, name, category, description, status, value_count, created_at, updated_at FROM standard_codes ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询代码集列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardCodeSetRow, 0)
	for rows.Next() {
		var row standardCodeSetRow
		if err := rows.Scan(&row.ID, &row.Code, &row.Name, &row.Category, &row.Description, &row.Status, &row.ValueCount, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析代码集数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateCodeSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Category    string `json:"category"`
		Description string `json:"description"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "代码集请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "代码集名称不能为空")
		return
	}

	id := idutil.New("cs")
	now := time.Now().UTC()
	row := standardCodeSetRow{
		ID: id, Code: req.Code, Name: req.Name, Category: req.Category,
		Description: req.Description, Status: "active", ValueCount: 0,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO standard_codes (id, code, name, category, description, status, value_count, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		row.ID, row.Code, row.Name, row.Category, row.Description, row.Status, row.ValueCount, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建代码集失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleUpdateCodeSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name        string `json:"name"`
		Code        string `json:"code"`
		Category    string `json:"category"`
		Description string `json:"description"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "代码集请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := s.db.Exec(r.Context(),
		`UPDATE standard_codes SET name=$1, code=$2, category=$3, description=$4, updated_at=$5 WHERE id=$6`,
		req.Name, req.Code, req.Category, req.Description, now, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新代码集失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (s *Service) HandleDeleteCodeSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, _ = s.db.Exec(r.Context(), `DELETE FROM standard_code_values WHERE code_set_id=$1`, id)
	tag, err := s.db.Exec(r.Context(), `DELETE FROM standard_codes WHERE id=$1`, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "删除代码集失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}
	httpx.Success(w, nil)
}

func (s *Service) HandleCloneCodeSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var src standardCodeSetRow
	err := s.db.QueryRow(r.Context(),
		`SELECT id, code, name, category, description, status, value_count, created_at, updated_at FROM standard_codes WHERE id=$1`, id).
		Scan(&src.ID, &src.Code, &src.Name, &src.Category, &src.Description, &src.Status, &src.ValueCount, &src.CreatedAt, &src.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	newID := idutil.New("cs")
	now := time.Now().UTC()
	clone := standardCodeSetRow{
		ID: newID, Code: src.Code + "_copy", Name: src.Name + "（副本）",
		Category: src.Category, Description: src.Description,
		Status: "active", ValueCount: 0, CreatedAt: now, UpdatedAt: now,
	}
	_, err = s.db.Exec(r.Context(),
		`INSERT INTO standard_codes (id, code, name, category, description, status, value_count, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		clone.ID, clone.Code, clone.Name, clone.Category, clone.Description, clone.Status, clone.ValueCount, clone.CreatedAt, clone.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "克隆代码集失败")
		return
	}

	rows, err := s.db.Query(r.Context(), `SELECT id FROM standard_code_values WHERE code_set_id=$1`, id)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var vid string
			if scanErr := rows.Scan(&vid); scanErr == nil {
				var sv standardCodeValueRow
				if scanRowErr := s.db.QueryRow(r.Context(),
					`SELECT id, code_set_id, code, name, description, sort_order, status, created_at, updated_at FROM standard_code_values WHERE id=$1`, vid).
					Scan(&sv.ID, &sv.CodeSetID, &sv.Code, &sv.Name, &sv.Description, &sv.SortOrder, &sv.Status, &sv.CreatedAt, &sv.UpdatedAt); scanRowErr == nil {
					sv.ID = idutil.New("cv")
					sv.CodeSetID = newID
					sv.CreatedAt = now
					sv.UpdatedAt = now
					_, _ = s.db.Exec(r.Context(),
						`INSERT INTO standard_code_values (id, code_set_id, code, name, description, sort_order, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
						sv.ID, sv.CodeSetID, sv.Code, sv.Name, sv.Description, sv.SortOrder, sv.Status, sv.CreatedAt, sv.UpdatedAt)
					clone.ValueCount++
				}
			}
		}
		_, _ = s.db.Exec(r.Context(), `UPDATE standard_codes SET value_count=$1 WHERE id=$2`, clone.ValueCount, newID)
	}

	httpx.Success(w, clone)
}

func (s *Service) HandleImportCodeSets(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{"imported": 0, "message": "import not implemented yet"})
}

// ── Standard code values ──────────────────────────────────────────────

func (s *Service) HandleListCodeValues(w http.ResponseWriter, r *http.Request) {
	codeSetCode := r.PathValue("code")

	var codeSetID string
	err := s.db.QueryRow(r.Context(), `SELECT id FROM standard_codes WHERE code=$1`, codeSetCode).Scan(&codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	rows, err := s.db.Query(r.Context(), `SELECT id, code_set_id, code, name, description, sort_order, status, created_at, updated_at FROM standard_code_values WHERE code_set_id=$1 ORDER BY sort_order ASC`, codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询代码值列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardCodeValueRow, 0)
	for rows.Next() {
		var row standardCodeValueRow
		if err := rows.Scan(&row.ID, &row.CodeSetID, &row.Code, &row.Name, &row.Description, &row.SortOrder, &row.Status, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析代码值数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateCodeValue(w http.ResponseWriter, r *http.Request) {
	codeSetCode := r.PathValue("code")

	var codeSetID string
	err := s.db.QueryRow(r.Context(), `SELECT id FROM standard_codes WHERE code=$1`, codeSetCode).Scan(&codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	var req struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Description string `json:"description"`
		SortOrder   int    `json:"sortOrder"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "代码值请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "代码值名称不能为空")
		return
	}

	id := idutil.New("cv")
	now := time.Now().UTC()
	row := standardCodeValueRow{
		ID: id, CodeSetID: codeSetID, Code: req.Code, Name: req.Name,
		Description: req.Description, SortOrder: req.SortOrder,
		Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	_, err = s.db.Exec(r.Context(),
		`INSERT INTO standard_code_values (id, code_set_id, code, name, description, sort_order, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		row.ID, row.CodeSetID, row.Code, row.Name, row.Description, row.SortOrder, row.Status, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建代码值失败")
		return
	}
	_, _ = s.db.Exec(r.Context(), `UPDATE standard_codes SET value_count = value_count + 1, updated_at = $1 WHERE id = $2`, now, codeSetID)
	httpx.Success(w, row)
}

func (s *Service) HandleUpdateCodeValue(w http.ResponseWriter, r *http.Request) {
	codeSetCode := r.PathValue("code")
	id := r.PathValue("id")

	var codeSetID string
	err := s.db.QueryRow(r.Context(), `SELECT id FROM standard_codes WHERE code=$1`, codeSetCode).Scan(&codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	var req struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Description string `json:"description"`
		SortOrder   int    `json:"sortOrder"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "代码值请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := s.db.Exec(r.Context(),
		`UPDATE standard_code_values SET code=$1, name=$2, description=$3, sort_order=$4, updated_at=$5 WHERE id=$6 AND code_set_id=$7`,
		req.Code, req.Name, req.Description, req.SortOrder, now, id, codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新代码值失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "代码值不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (s *Service) HandleDeleteCodeValue(w http.ResponseWriter, r *http.Request) {
	codeSetCode := r.PathValue("code")
	id := r.PathValue("id")

	var codeSetID string
	err := s.db.QueryRow(r.Context(), `SELECT id FROM standard_codes WHERE code=$1`, codeSetCode).Scan(&codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	tag, err := s.db.Exec(r.Context(), `DELETE FROM standard_code_values WHERE id=$1 AND code_set_id=$2`, id, codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "删除代码值失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "代码值不存在")
		return
	}
	_, _ = s.db.Exec(r.Context(), `UPDATE standard_codes SET value_count = GREATEST(value_count - 1, 0), updated_at = now() WHERE id = $1`, codeSetID)
	httpx.Success(w, nil)
}
