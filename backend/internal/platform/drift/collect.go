package drift

// 元数据采集作业客户端：契约见 drift 仓库 docs/drift-metadata-collect-contract.md。
// 采集执行（连库/遍历表/抽列/过滤）全部由 Drift 承接，DataGov 仅提交作业、
// 轮询状态、分页拉取结果。风格与 query.go 保持一致。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrCollectJobRejected     = errors.New("drift collect job rejected")
	ErrCollectJobFailed       = errors.New("drift collect job failed")
	ErrCollectJobTimeout      = errors.New("drift collect job timed out")
	ErrCollectConcurrencyFull = errors.New("drift collect concurrency exhausted")
)

// collectPollInterval 采集作业轮询间隔（采集比查询慢，1s 足够）。
const collectPollInterval = time.Second

// CreateCollectJobRequest 对应 Drift POST /api/v1/collect-jobs。
type CreateCollectJobRequest struct {
	ConnectionID    int64    `json:"connection_id"`
	Scope           string   `json:"scope"`
	IncludePatterns []string `json:"include_patterns,omitempty"`
	ExcludePatterns []string `json:"exclude_patterns,omitempty"`
	MaxTables       int      `json:"max_tables,omitempty"`
	WithRowEstimate bool     `json:"with_row_estimate,omitempty"`
	ExternalRef     string   `json:"external_ref,omitempty"`
}

// CollectJob 是 Drift 采集作业的精简视图。
type CollectJob struct {
	ID               string `json:"collect_job_id"`
	Status           string `json:"status"`
	Progress         int    `json:"progress"`
	TablesDiscovered int    `json:"tables_discovered"`
	TablesCollected  int    `json:"tables_collected"`
	Error            string `json:"error,omitempty"`
}

// CollectedColumn 是采集结果中的列信息。
type CollectedColumn struct {
	Name      string `json:"name"`
	DataType  string `json:"data_type"`
	Nullable  bool   `json:"nullable"`
	IsPrimary bool   `json:"is_primary"`
	Comment   string `json:"comment"`
	Ordinal   int    `json:"ordinal"`
}

// CollectedTable 是采集结果中的表信息（table_name 可能为 schema.table）。
type CollectedTable struct {
	TableName        string            `json:"table_name"`
	Comment          string            `json:"comment"`
	RowCountEstimate int64             `json:"row_count_estimate"`
	Columns          []CollectedColumn `json:"columns"`
}

// CollectJobResultsPage 是结果的单页视图。
type CollectJobResultsPage struct {
	Items      []CollectedTable `json:"items"`
	NextCursor string           `json:"nextCursor,omitempty"`
	Truncated  bool             `json:"truncated"`
}

// CreateCollectJob 提交采集作业。
func (c *Client) CreateCollectJob(ctx context.Context, inst Instance, req CreateCollectJobRequest) (CollectJob, error) {
	var job CollectJob
	path := inst.Endpoint + "/api/v1/collect-jobs"
	payload, err := json.Marshal(req)
	if err != nil {
		return job, err
	}
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodPost, path, payload)
	if err != nil {
		return job, err
	}
	if status == http.StatusTooManyRequests {
		return job, fmt.Errorf("%w: %s", ErrCollectConcurrencyFull, string(body))
	}
	if status != http.StatusAccepted && status != http.StatusOK {
		if status == http.StatusBadRequest {
			return job, fmt.Errorf("%w: %s", ErrCollectJobRejected, string(body))
		}
		return job, fmt.Errorf("drift create collect job error %d: %s", status, string(body))
	}

	var envelope struct {
		CollectJob CollectJob `json:"collect_job"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return job, fmt.Errorf("drift collect job decode failed: %w", err)
	}
	if envelope.CollectJob.ID == "" {
		return job, errors.New("drift collect job response missing collect_job_id")
	}
	return envelope.CollectJob, nil
}

// GetCollectJob 查询采集作业状态。
func (c *Client) GetCollectJob(ctx context.Context, inst Instance, jobID string) (CollectJob, error) {
	var job CollectJob
	path := fmt.Sprintf("%s/api/v1/collect-jobs/%s", inst.Endpoint, url.PathEscape(jobID))
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodGet, path, nil)
	if err != nil {
		return job, err
	}
	if status != http.StatusOK {
		return job, fmt.Errorf("drift get collect job error %d: %s", status, string(body))
	}
	var envelope struct {
		CollectJob CollectJob `json:"collect_job"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return job, fmt.Errorf("drift collect job decode failed: %w", err)
	}
	return envelope.CollectJob, nil
}

// GetCollectJobResultsPage 拉取采集结果单页（cursor 为空表示第一页）。
func (c *Client) GetCollectJobResultsPage(ctx context.Context, inst Instance, jobID, cursor string) (CollectJobResultsPage, error) {
	var page CollectJobResultsPage
	path := fmt.Sprintf("%s/api/v1/collect-jobs/%s/results", inst.Endpoint, url.PathEscape(jobID))
	if cursor != "" {
		path += "?cursor=" + url.QueryEscape(cursor)
	}
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodGet, path, nil)
	if err != nil {
		return page, err
	}
	if status != http.StatusOK {
		return page, fmt.Errorf("drift get collect results error %d: %s", status, string(body))
	}
	var envelope struct {
		Items      []CollectedTable `json:"items"`
		NextCursor *string          `json:"next_cursor"`
		CollectJob struct {
			TablesCollected int  `json:"tables_collected"`
			Truncated       bool `json:"truncated"`
		} `json:"collect_job"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return page, fmt.Errorf("drift collect results decode failed: %w", err)
	}
	page.Items = envelope.Items
	if envelope.NextCursor != nil {
		page.NextCursor = *envelope.NextCursor
	}
	page.Truncated = envelope.CollectJob.Truncated
	return page, nil
}

// WaitCollectJob 轮询直到作业进入终态或超时。onPoll 非 nil 时每次轮询回调
//（供上层同步进度到任务表），回调内不应做重活。
func (c *Client) WaitCollectJob(ctx context.Context, inst Instance, jobID string, timeout time.Duration, onPoll func(CollectJob)) (CollectJob, error) {
	deadline := time.Now().Add(timeout)
	for {
		job, err := c.GetCollectJob(ctx, inst, jobID)
		if err != nil {
			return job, err
		}
		if onPoll != nil {
			onPoll(job)
		}
		switch strings.ToUpper(job.Status) {
		case "SUCCEEDED":
			return job, nil
		case "FAILED", "CANCELED":
			if job.Error != "" {
				return job, fmt.Errorf("%w: %s", ErrCollectJobFailed, job.Error)
			}
			return job, fmt.Errorf("%w: status=%s", ErrCollectJobFailed, job.Status)
		}
		if time.Now().After(deadline) {
			return job, ErrCollectJobTimeout
		}
		select {
		case <-ctx.Done():
			return job, ctx.Err()
		case <-time.After(collectPollInterval):
		}
	}
}

// FetchAllCollectResults 循环翻页收取全量采集结果。
func (c *Client) FetchAllCollectResults(ctx context.Context, inst Instance, jobID string) ([]CollectedTable, bool, error) {
	tables := make([]CollectedTable, 0)
	truncated := false
	cursor := ""
	for {
		page, err := c.GetCollectJobResultsPage(ctx, inst, jobID, cursor)
		if err != nil {
			return nil, false, err
		}
		tables = append(tables, page.Items...)
		truncated = truncated || page.Truncated
		if page.NextCursor == "" {
			return tables, truncated, nil
		}
		cursor = page.NextCursor
	}
}

// RunCollectJob 一站式：提交作业、等待完成并收取全量结果。
func (c *Client) RunCollectJob(ctx context.Context, inst Instance, req CreateCollectJobRequest, timeout time.Duration, onPoll func(CollectJob)) (CollectJob, []CollectedTable, error) {
	job, err := c.CreateCollectJob(ctx, inst, req)
	if err != nil {
		return job, nil, err
	}
	job, err = c.WaitCollectJob(ctx, inst, job.ID, timeout, onPoll)
	if err != nil {
		return job, nil, err
	}
	tables, truncated, err := c.FetchAllCollectResults(ctx, inst, job.ID)
	if err != nil {
		return job, nil, err
	}
	_ = truncated // 截断信息由上层通过 job.TablesDiscovered 与 len(tables) 对比感知
	return job, tables, nil
}
