package metadata

// 进程内采集调度器：time.Ticker 周期扫描到期的非手动任务并触发采集。
// 不引入 cron 依赖；30 秒级精度对元数据采集场景足够。
// 挂载点：cmd/datagov-api/main.go，生命周期复用 signal.NotifyContext 的 ctx。

import (
	"context"
	"strconv"
	"strings"
	"time"
)

const defaultCollectSchedulerInterval = 30 * time.Second

// ComputeNextCollectRun 按调度配置计算下一次运行时间（纯函数，便于单测）。
//   - interval：schedule_value 为分钟数（正整数），next = from + N 分钟
//   - daily：schedule_value 为 "HH:MM"，next = 当天该时刻，已过则顺延次日
//   - manual/非法配置：返回 ok=false（不进入调度）
func ComputeNextCollectRun(scheduleType, scheduleValue string, from time.Time) (time.Time, bool) {
	switch strings.ToLower(strings.TrimSpace(scheduleType)) {
	case "interval":
		minutes, err := strconv.Atoi(strings.TrimSpace(scheduleValue))
		if err != nil || minutes <= 0 {
			return time.Time{}, false
		}
		return from.Add(time.Duration(minutes) * time.Minute), true
	case "daily":
		parts := strings.Split(strings.TrimSpace(scheduleValue), ":")
		if len(parts) != 2 {
			return time.Time{}, false
		}
		hour, errHour := strconv.Atoi(parts[0])
		minute, errMinute := strconv.Atoi(parts[1])
		if errHour != nil || errMinute != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
			return time.Time{}, false
		}
		next := time.Date(from.Year(), from.Month(), from.Day(), hour, minute, 0, 0, from.Location())
		if !next.After(from) {
			next = next.AddDate(0, 0, 1)
		}
		return next, true
	default:
		return time.Time{}, false
	}
}

// StartCollectScheduler 启动后台调度 goroutine；ctx 取消时自动退出。
func (service *Service) StartCollectScheduler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = defaultCollectSchedulerInterval
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		service.logger.Info("collect scheduler started", "interval", interval.String())
		for {
			select {
			case <-ctx.Done():
				service.logger.Info("collect scheduler stopped")
				return
			case <-ticker.C:
				service.dispatchDueCollectTasks(ctx)
			}
		}
	}()
}

// dispatchDueCollectTasks 扫描到期任务：先推进 next_run_at（防止执行期间重复扫描），再触发采集。
func (service *Service) dispatchDueCollectTasks(ctx context.Context) {
	rows, err := service.db.Query(ctx, `
		SELECT id, schedule_type, schedule_value
		FROM metadata_collect_tasks
		WHERE schedule_type <> 'manual'
		  AND status NOT IN ('paused', 'running')
		  AND next_run_at IS NOT NULL
		  AND next_run_at <= now()
	`)
	if err != nil {
		service.logger.Warn("collect scheduler scan failed", "error", err)
		return
	}
	type dueTask struct {
		ID            string
		ScheduleType  string
		ScheduleValue string
	}
	due := make([]dueTask, 0)
	for rows.Next() {
		var task dueTask
		if err := rows.Scan(&task.ID, &task.ScheduleType, &task.ScheduleValue); err != nil {
			rows.Close()
			service.logger.Warn("collect scheduler scan row failed", "error", err)
			return
		}
		due = append(due, task)
	}
	rows.Close()

	for _, task := range due {
		if next, ok := ComputeNextCollectRun(task.ScheduleType, task.ScheduleValue, time.Now()); ok {
			_, _ = service.db.Exec(ctx, `
				UPDATE metadata_collect_tasks SET next_run_at = $2, next_run = $3 WHERE id = $1
			`, task.ID, next.UTC(), next.Format(collectRunLayout))
		} else {
			// 调度配置非法：摘除 next_run_at，避免每轮空转。
			_, _ = service.db.Exec(ctx, `
				UPDATE metadata_collect_tasks SET next_run_at = NULL, next_run = '调度配置无效' WHERE id = $1
			`, task.ID)
		}
		if _, err := service.StartCollectTask(ctx, task.ID, "schedule"); err != nil {
			service.logger.Warn("collect scheduler trigger failed", "taskId", task.ID, "error", err)
		}
	}
}
