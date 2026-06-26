// Vite plugin mocking task-ops API in dev mode
// Uses Vite middleware directly (no MSW service worker needed)
import type { Plugin } from "vite";

const MOCK_PATHS = [
  "/api/v1/development/task-ops-overview",
  "/api/v1/development/task-ops-instances",
  "/api/v1/development/task-ops-logs",
  "/api/v1/development/task-ops-recovery-plans",
  "/api/v1/development/task-ops-alerts",
  "/api/v1/development/task-ops-queues",
];

function matchMockPath(url: string): string | null {
  for (const prefix of MOCK_PATHS) {
    if (url.startsWith(prefix)) return prefix;
  }
  return null;
}

// In-memory mutable stores
const instances = [
  { id: "inst-001", taskName: "每日ETL数据管道", instanceId: "etl_daily_20240624_001", bizDate: "2024-06-24", status: "running", priority: "high", owner: "张晓明", resourceGroup: "core-etl", startTime: "2024-06-24 02:00:00", endTime: "", duration: "47分钟", retryCount: 0, errorMessage: "" },
  { id: "inst-002", taskName: "用户画像计算任务", instanceId: "profile_20240624_002", bizDate: "2024-06-24", status: "success", priority: "high", owner: "李华", resourceGroup: "compute-tier1", startTime: "2024-06-24 01:00:00", endTime: "2024-06-24 01:35:00", duration: "35分钟", retryCount: 0, errorMessage: "" },
  { id: "inst-003", taskName: "ODS层增量同步", instanceId: "ods_sync_20240624_003", bizDate: "2024-06-24", status: "failed", priority: "high", owner: "王芳", resourceGroup: "data-sync", startTime: "2024-06-24 03:00:00", endTime: "2024-06-24 03:12:00", duration: "12分钟", retryCount: 2, errorMessage: "java.sql.SQLException: Connection refused to mysql-master:3306 after 3 retries. Last error: timeout waiting for connection from pool." },
  { id: "inst-004", taskName: "实时风控特征计算", instanceId: "risk_feature_20240624_004", bizDate: "2024-06-24", status: "running", priority: "high", owner: "赵强", resourceGroup: "realtime-compute", startTime: "2024-06-24 08:15:00", endTime: "", duration: "22分钟", retryCount: 0, errorMessage: "" },
  { id: "inst-005", taskName: "数据质量监控扫描", instanceId: "dq_scan_20240624_005", bizDate: "2024-06-24", status: "waiting", priority: "medium", owner: "孙丽", resourceGroup: "quality-check", startTime: "", endTime: "", duration: "—", retryCount: 0, errorMessage: "" },
  { id: "inst-006", taskName: "Hive分区归档任务", instanceId: "hive_archive_20240624_006", bizDate: "2024-06-24", status: "delayed", priority: "medium", owner: "周伟", resourceGroup: "storage-ops", startTime: "2024-06-24 04:30:00", endTime: "", duration: "1小时12分钟", retryCount: 0, errorMessage: "上游依赖未完成: ods_sync_20240624_003 处于失败状态，等待重试策略生效。预计延迟 45 分钟。" },
  { id: "inst-007", taskName: "ClickHouse物化视图刷新", instanceId: "ck_mv_refresh_20240624_007", bizDate: "2024-06-24", status: "success", priority: "medium", owner: "张晓明", resourceGroup: "olap-compute", startTime: "2024-06-24 05:00:00", endTime: "2024-06-24 05:18:00", duration: "18分钟", retryCount: 0, errorMessage: "" },
  { id: "inst-008", taskName: "MySQL到Kafka CDC同步", instanceId: "cdc_sync_20240624_008", bizDate: "2024-06-24", status: "running", priority: "high", owner: "李华", resourceGroup: "streaming-cdc", startTime: "2024-06-24 06:00:00", endTime: "", duration: "8分钟", retryCount: 1, errorMessage: "" },
];

const logs = [
  { id: "log-001", instanceId: "inst-003", level: "error", time: "2024-06-24 03:12:31", message: "Failed to establish JDBC connection: jdbc:mysql://mysql-master:3306/ods_db. Cause: Connection refused" },
  { id: "log-002", instanceId: "inst-003", level: "warn", time: "2024-06-24 03:11:00", message: "Retry 2/3: attempting reconnection to mysql-master:3306" },
  { id: "log-003", instanceId: "inst-003", level: "info", time: "2024-06-24 03:10:00", message: "Starting ODS incremental sync for table: ods_order_detail (partition: dt=2024-06-24)" },
  { id: "log-004", instanceId: "inst-001", level: "info", time: "2024-06-24 02:45:00", message: "Stage 3/5: Loading fact_sales table — 1,245,600 rows processed (38.2 GB)" },
  { id: "log-005", instanceId: "inst-001", level: "info", time: "2024-06-24 02:30:00", message: "Stage 2/5: Dimension SCD type-2 merge complete for dim_product (12,340 changes)" },
  { id: "log-006", instanceId: "inst-006", level: "warn", time: "2024-06-24 04:35:00", message: "Waiting for upstream: task ods_sync_20240624_003 has not completed within SLA window" },
  { id: "log-007", instanceId: "inst-008", level: "info", time: "2024-06-24 06:05:00", message: "CDC connector started: mysql-bin.000245 position 44329188" },
  { id: "log-008", instanceId: "inst-004", level: "info", time: "2024-06-24 08:30:00", message: "Flink job running: parallelism=8, checkpoint interval=60s, watermark lag=2.3s" },
];

const recoveryPlans = [
  { id: "rec-001", instanceId: "inst-003", taskName: "ODS层增量同步", planType: "自动重试", status: "open", owner: "王芳", createdAt: "2024-06-24 03:13", impact: "下游 7 个任务依赖该实例，包括 ETL 管道 (inst-001) 和 Hive 归档 (inst-006)。数据延迟窗口 2 小时。", suggestion: "建议检查 mysql-master 3306 端口可达性，确认连接池配置（maxLifetime=30min 可能过短）。若数据库正常，可手动重跑实例。" },
  { id: "rec-002", instanceId: "inst-006", taskName: "Hive分区归档任务", planType: "依赖等待", status: "reviewing", owner: "周伟", createdAt: "2024-06-24 04:45", impact: "归档延迟影响查询性能，历史分区扫描将回退到全表扫描。预计影响 3 个报表任务。", suggestion: "等待上游 ODS 同步恢复后自动触发。如紧急，可跳过今日归档，手动执行分区合并脚本。" },
  { id: "rec-003", instanceId: "inst-005", taskName: "数据质量监控扫描", planType: "资源调度", status: "closed", owner: "孙丽", createdAt: "2024-06-24 06:00", impact: "质量扫描等待 quality-check 资源组释放，当前资源组运行 3 个高优任务。", suggestion: "已手动提升资源组优先级，quality-check 扩容至 8 核。实例已排队等待调度。" },
];

const alertsStore = [
  { id: "alert-001", name: "失败实例 >= 3", condition: "最近 1 小时内失败实例数量 ≥ 3", channels: "企业微信 · 邮件", subscribers: 8, status: "enabled", lastTriggered: "2024-06-24 03:13" },
  { id: "alert-002", name: "队列压力 > 80%", condition: "任一资源组容量使用率 > 80% 持续 5 分钟", channels: "企业微信 · 短信", subscribers: 5, status: "enabled", lastTriggered: "2024-06-24 06:15" },
  { id: "alert-003", name: "实例延迟 > SLA", condition: "实例超过调度窗口 30 分钟仍未启动", channels: "钉钉 · 邮件", subscribers: 6, status: "enabled", lastTriggered: "2024-06-24 04:35" },
  { id: "alert-004", name: "每日ETL耗时异常", condition: "每日 ETL 管道耗时超过历史均值 2σ", channels: "企业微信", subscribers: 3, status: "paused", lastTriggered: "2024-06-23 02:58" },
];

const queuesStore = [
  { id: "queue-001", name: "core-etl", running: 2, waiting: 1, capacity: 67, status: "busy", owner: "张晓明" },
  { id: "queue-002", name: "compute-tier1", running: 3, waiting: 0, capacity: 38, status: "normal", owner: "李华" },
  { id: "queue-003", name: "data-sync", running: 1, waiting: 2, capacity: 85, status: "busy", owner: "王芳" },
  { id: "queue-004", name: "realtime-compute", running: 2, waiting: 0, capacity: 25, status: "idle", owner: "赵强" },
  { id: "queue-005", name: "streaming-cdc", running: 1, waiting: 1, capacity: 52, status: "normal", owner: "李华" },
];

function json(res: import("http").ServerResponse, data: unknown, status = 200) {
  res.statusCode = status;
  res.setHeader("Content-Type", "application/json; charset=utf-8");
  res.end(JSON.stringify({ code: 0, message: "success", data }));
}

function jsonError(res: import("http").ServerResponse, message: string, status = 400) {
  res.statusCode = status;
  res.setHeader("Content-Type", "application/json; charset=utf-8");
  res.end(JSON.stringify({ code: status, message }));
}

async function readBody(req: import("http").IncomingMessage): Promise<Record<string, unknown>> {
  const chunks: Buffer[] = [];
  for await (const chunk of req) chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk));
  return JSON.parse(Buffer.concat(chunks).toString());
}

export function mockApiPlugin(): Plugin {
  return {
    name: "msw-mock-api",
    configureServer(viteServer) {
      viteServer.middlewares.use(async (req, res, next) => {
        const url = req.url || "";
        if (!matchMockPath(url)) return next();

        const method = req.method || "GET";

        try {
          // --- Overview ---
          if (url === "/api/v1/development/task-ops-overview") {
            return json(res, { todayInstances: 128, runningInstances: 12, failedInstances: 3, delayedInstances: 2, avgRecoveryMinutes: 8, queuePressure: 64 });
          }

          // --- Instances ---
          if (url.startsWith("/api/v1/development/task-ops-instances")) {
            const rerunMatch = url.match(/^\/api\/v1\/development\/task-ops-instances\/(.+)\/rerun$/);
            const stopMatch = url.match(/^\/api\/v1\/development\/task-ops-instances\/(.+)\/stop$/);

            if (rerunMatch && method === "POST") {
              const id = rerunMatch[1];
              const idx = instances.findIndex((i) => i.id === id);
              if (idx === -1) return jsonError(res, "实例不存在", 404);
              instances[idx] = { ...instances[idx], status: "running", retryCount: instances[idx].retryCount + 1, duration: "0分钟", errorMessage: "" };
              return json(res, instances[idx]);
            }

            if (stopMatch && method === "POST") {
              const id = stopMatch[1];
              const idx = instances.findIndex((i) => i.id === id);
              if (idx === -1) return jsonError(res, "实例不存在", 404);
              instances[idx] = { ...instances[idx], status: "failed", endTime: new Date().toISOString().replace("T", " ").slice(0, 19), errorMessage: "用户手动终止" };
              return json(res, instances[idx]);
            }

            const parsedUrl = new URL(url, "http://localhost");
            const statusFilter = parsedUrl.searchParams.get("status") || "all";
            const keyword = parsedUrl.searchParams.get("keyword") || "";
            let filtered = [...instances];
            if (statusFilter !== "all") filtered = filtered.filter((i) => i.status === statusFilter);
            if (keyword) {
              const kw = keyword.toLowerCase();
              filtered = filtered.filter((i) => i.taskName.toLowerCase().includes(kw) || i.instanceId.toLowerCase().includes(kw) || i.owner.toLowerCase().includes(kw) || i.resourceGroup.toLowerCase().includes(kw));
            }
            return json(res, filtered);
          }

          // --- Logs ---
          if (url.startsWith("/api/v1/development/task-ops-logs")) {
            const parsedUrl = new URL(url, "http://localhost");
            const instanceId = parsedUrl.searchParams.get("instanceId");
            let filtered = [...logs];
            if (instanceId) filtered = filtered.filter((l) => l.instanceId === instanceId);
            return json(res, filtered);
          }

          // --- Recovery Plans ---
          if (url.startsWith("/api/v1/development/task-ops-recovery-plans")) {
            const statusMatch = url.match(/^\/api\/v1\/development\/task-ops-recovery-plans\/(.+)\/status$/);
            if (statusMatch && method === "PUT") {
              const id = statusMatch[1];
              const idx = recoveryPlans.findIndex((p) => p.id === id);
              if (idx === -1) return jsonError(res, "恢复计划不存在", 404);
              const body = await readBody(req);
              recoveryPlans[idx] = { ...recoveryPlans[idx], status: body.status as string };
              return json(res, recoveryPlans[idx]);
            }
            return json(res, [...recoveryPlans]);
          }

          // --- Alerts ---
          if (url.startsWith("/api/v1/development/task-ops-alerts")) {
            const statusMatch = url.match(/^\/api\/v1\/development\/task-ops-alerts\/(.+)\/status$/);
            if (statusMatch && method === "PUT") {
              const id = statusMatch[1];
              const idx = alertsStore.findIndex((a) => a.id === id);
              if (idx === -1) return jsonError(res, "告警不存在", 404);
              const body = await readBody(req);
              alertsStore[idx] = { ...alertsStore[idx], status: body.status as string };
              return json(res, alertsStore[idx]);
            }
            return json(res, [...alertsStore]);
          }

          // --- Queues ---
          if (url === "/api/v1/development/task-ops-queues") {
            return json(res, [...queuesStore]);
          }

          next();
        } catch {
          next();
        }
      });
    },
  };
}
