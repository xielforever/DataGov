package metadata

// 采集编排纯函数单测：调度时间计算、错误中文映射、耗时格式化、表名解析。
// collectPatterns 等依赖 *pgxpool.Pool 的路径由集成测试与冒烟脚本覆盖。

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"datagov/backend/internal/platform/drift"
)

func TestComputeNextCollectRun(t *testing.T) {
	base := time.Date(2026, 2, 10, 10, 30, 0, 0, time.UTC)
	cases := []struct {
		name          string
		scheduleType  string
		scheduleValue string
		want          time.Time
		wantOK        bool
	}{
		{"interval 正常", "interval", "30", base.Add(30 * time.Minute), true},
		{"interval 带空白", " Interval ", " 15 ", base.Add(15 * time.Minute), true},
		{"interval 非正整数", "interval", "0", time.Time{}, false},
		{"interval 非数字", "interval", "abc", time.Time{}, false},
		{"daily 未到当天顺延当天", "daily", "23:00", time.Date(2026, 2, 10, 23, 0, 0, 0, time.UTC), true},
		{"daily 已过顺延次日", "daily", "02:00", time.Date(2026, 2, 11, 2, 0, 0, 0, time.UTC), true},
		{"daily 恰为当前时刻顺延次日", "daily", "10:30", time.Date(2026, 2, 11, 10, 30, 0, 0, time.UTC), true},
		{"daily 非法格式", "daily", "0230", time.Time{}, false},
		{"daily 小时越界", "daily", "24:00", time.Time{}, false},
		{"daily 分钟越界", "daily", "10:60", time.Time{}, false},
		{"manual 不调度", "manual", "", time.Time{}, false},
		{"未知类型不调度", "cron", "* * * * *", time.Time{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ComputeNextCollectRun(tc.scheduleType, tc.scheduleValue, base)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if ok && !got.Equal(tc.want) {
				t.Errorf("next = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCollectErrorMessage(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"不支持类型", ErrSyncNotSupported, "该数据源类型暂不支持通过 Drift 采集，当前支持 MySQL/PostgreSQL"},
		{"未绑定实例", ErrNoDriftBinding, "数据源未绑定 Drift 实例，无法执行采集"},
		{"数据面未配置", ErrDriftNotConfigured, "Drift 数据面未配置，无法执行采集"},
		{"并发已满", fmt.Errorf("%w: busy", drift.ErrCollectConcurrencyFull), "Drift 采集并发已满，请稍后重试"},
		{"作业超时", drift.ErrCollectJobTimeout, "采集作业执行超时，请检查 Drift 数据面状态"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := collectErrorMessage(tc.err); got != tc.want {
				t.Errorf("collectErrorMessage() = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("作业拒绝携带原因", func(t *testing.T) {
		err := fmt.Errorf("%w: connection not found", drift.ErrCollectJobRejected)
		got := collectErrorMessage(err)
		if got != "Drift 拒绝了采集作业："+err.Error() {
			t.Errorf("unexpected message: %q", got)
		}
	})
	t.Run("作业失败携带原因", func(t *testing.T) {
		err := fmt.Errorf("%w: connect refused", drift.ErrCollectJobFailed)
		got := collectErrorMessage(err)
		if got != "采集作业执行失败："+err.Error() {
			t.Errorf("unexpected message: %q", got)
		}
	})
	t.Run("未知错误兜底", func(t *testing.T) {
		got := collectErrorMessage(errors.New("boom"))
		if got != "采集执行失败：boom" {
			t.Errorf("unexpected message: %q", got)
		}
	})
}

func TestFormatCollectDuration(t *testing.T) {
	cases := []struct {
		elapsed time.Duration
		want    string
	}{
		{500 * time.Millisecond, "1秒内"},
		{time.Second, "1秒"},
		{59 * time.Second, "59秒"},
		{60 * time.Second, "1分00秒"},
		{2*time.Minute + 5*time.Second, "2分05秒"},
	}
	for _, tc := range cases {
		if got := formatCollectDuration(tc.elapsed); got != tc.want {
			t.Errorf("formatCollectDuration(%v) = %q, want %q", tc.elapsed, got, tc.want)
		}
	}
}

func TestParseTableRefForCollect(t *testing.T) {
	cases := []struct {
		raw        string
		defSchema  string
		wantSchema string
		wantTable  string
	}{
		{"ods_orders", "public", "public", "ods_orders"},
		{"sales.dim_users", "public", "sales", "dim_users"},
		{" analytics . fact_pv ", "public", "analytics", "fact_pv"},
		{"", "public", "public", ""},
	}
	for _, tc := range cases {
		schema, table := parseTableRef(tc.raw, tc.defSchema)
		if schema != tc.wantSchema || table != tc.wantTable {
			t.Errorf("parseTableRef(%q) = (%q, %q), want (%q, %q)", tc.raw, schema, table, tc.wantSchema, tc.wantTable)
		}
	}
}
