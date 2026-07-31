package drift

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"datagov/backend/internal/platform/idutil"
)

var (
	ErrQueryJobRejected     = errors.New("drift query job rejected")
	ErrQueryJobFailed       = errors.New("drift query job failed")
	ErrQueryJobTimeout      = errors.New("drift query job timed out")
	ErrQueryConcurrencyFull = errors.New("drift query concurrency exhausted")
)

// CreateQueryJobRequest 对应 Drift POST /api/v1/query-jobs。
type CreateQueryJobRequest struct {
	ConnectionID int64  `json:"connection_id"`
	SQL          string `json:"sql"`
	Dialect      string `json:"dialect"`
	Limit        int    `json:"limit"`
	ExternalRef  string `json:"external_ref,omitempty"`
}

// QueryJob 是 Drift 查询任务的精简视图。
type QueryJob struct {
	ID     string `json:"query_job_id"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// QueryJobResults 是第一页查询结果。
type QueryJobResults struct {
	Items      []map[string]any `json:"items"`
	RowCount   int              `json:"rowCount"`
	Truncated  bool             `json:"truncated"`
	NextCursor string           `json:"nextCursor,omitempty"`
}

// CreateQueryJob 提交只读 SQL 执行任务。
// Drift 对 POST /api/v1/query-jobs 强制 Idempotency-Key（缺失拒 400 MISSING_IDEMPOTENCY_KEY）：
// 优先复用 external_ref（已含唯一 runID），缺省时随机生成。
func (c *Client) CreateQueryJob(ctx context.Context, inst Instance, req CreateQueryJobRequest) (QueryJob, error) {
	var job QueryJob
	path := inst.Endpoint + "/api/v1/query-jobs"
	payload, err := json.Marshal(req)
	if err != nil {
		return job, err
	}
	idempotencyKey := req.ExternalRef
	if idempotencyKey == "" {
		idempotencyKey = idutil.New("idem")
	}
	body, status, err := c.authorizedRequestWithHeaders(ctx, inst, http.MethodPost, path, payload,
		map[string]string{"Idempotency-Key": idempotencyKey})
	if err != nil {
		return job, err
	}
	if status == http.StatusTooManyRequests {
		return job, fmt.Errorf("%w: %s", ErrQueryConcurrencyFull, string(body))
	}
	if status != http.StatusAccepted && status != http.StatusOK {
		if status == http.StatusBadRequest && strings.Contains(strings.ToLower(string(body)), "sql") {
			return job, fmt.Errorf("%w: %s", ErrQueryJobRejected, string(body))
		}
		return job, fmt.Errorf("drift create query job error %d: %s", status, string(body))
	}

	var envelope struct {
		QueryJob QueryJob `json:"query_job"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return job, fmt.Errorf("drift query job decode failed: %w", err)
	}
	if envelope.QueryJob.ID == "" {
		return job, errors.New("drift query job response missing query_job_id")
	}
	return envelope.QueryJob, nil
}

// GetQueryJob 查询任务状态。
func (c *Client) GetQueryJob(ctx context.Context, inst Instance, jobID string) (QueryJob, error) {
	var job QueryJob
	path := fmt.Sprintf("%s/api/v1/query-jobs/%s", inst.Endpoint, jobID)
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodGet, path, nil)
	if err != nil {
		return job, err
	}
	if status != http.StatusOK {
		return job, fmt.Errorf("drift get query job error %d: %s", status, string(body))
	}
	var envelope struct {
		QueryJob QueryJob `json:"query_job"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return job, fmt.Errorf("drift query job decode failed: %w", err)
	}
	return envelope.QueryJob, nil
}

// GetQueryJobResults 读取任务结果第一页。
func (c *Client) GetQueryJobResults(ctx context.Context, inst Instance, jobID string) (QueryJobResults, error) {
	var results QueryJobResults
	path := fmt.Sprintf("%s/api/v1/query-jobs/%s/results", inst.Endpoint, jobID)
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodGet, path, nil)
	if err != nil {
		return results, err
	}
	if status != http.StatusOK {
		return results, fmt.Errorf("drift get query results error %d: %s", status, string(body))
	}
	var envelope struct {
		Items      []map[string]any `json:"items"`
		NextCursor *string          `json:"next_cursor"`
		Page       struct {
			Rows      []map[string]any `json:"rows"`
			RowCount  int              `json:"row_count"`
			NextCursor string          `json:"next_cursor"`
		} `json:"page"`
		QueryJob struct {
			RowCount        int  `json:"row_count"`
			ResultTruncated bool `json:"result_truncated"`
		} `json:"query_job"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return results, fmt.Errorf("drift query results decode failed: %w", err)
	}
	results.Items = envelope.Items
	if len(results.Items) == 0 {
		results.Items = envelope.Page.Rows
	}
	results.RowCount = envelope.QueryJob.RowCount
	if results.RowCount == 0 {
		results.RowCount = envelope.Page.RowCount
	}
	if results.RowCount == 0 {
		results.RowCount = len(results.Items)
	}
	results.Truncated = envelope.QueryJob.ResultTruncated
	if envelope.NextCursor != nil {
		results.NextCursor = *envelope.NextCursor
	} else if envelope.Page.NextCursor != "" {
		results.NextCursor = envelope.Page.NextCursor
	}
	return results, nil
}

// WaitQueryJob 轮询直到任务进入终态或超时。
func (c *Client) WaitQueryJob(ctx context.Context, inst Instance, jobID string, timeout time.Duration) (QueryJob, error) {
	deadline := time.Now().Add(timeout)
	for {
		job, err := c.GetQueryJob(ctx, inst, jobID)
		if err != nil {
			return job, err
		}
		switch strings.ToUpper(job.Status) {
		case "SUCCEEDED":
			return job, nil
		case "FAILED", "CANCELED":
			if job.Error != "" {
				return job, fmt.Errorf("%w: %s", ErrQueryJobFailed, job.Error)
			}
			return job, fmt.Errorf("%w: status=%s", ErrQueryJobFailed, job.Status)
		}
		if time.Now().After(deadline) {
			return job, ErrQueryJobTimeout
		}
		select {
		case <-ctx.Done():
			return job, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// RunQueryJob 创建任务、等待完成并返回结果第一页。
func (c *Client) RunQueryJob(ctx context.Context, inst Instance, req CreateQueryJobRequest, timeout time.Duration) (QueryJob, QueryJobResults, error) {
	job, err := c.CreateQueryJob(ctx, inst, req)
	if err != nil {
		return job, QueryJobResults{}, err
	}
	job, err = c.WaitQueryJob(ctx, inst, job.ID, timeout)
	if err != nil {
		return job, QueryJobResults{}, err
	}
	results, err := c.GetQueryJobResults(ctx, inst, job.ID)
	return job, results, err
}
