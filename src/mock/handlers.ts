import { http, HttpResponse } from "msw";
import {
  taskOpsOverview,
  taskOpsInstances,
  taskOpsLogs,
  taskOpsRecoveryPlans,
  taskOpsAlerts,
  taskOpsQueues,
} from "./data";

// In-memory mutable copies for mutation handlers
const instances = [...taskOpsInstances];
const recoveryPlans = [...taskOpsRecoveryPlans];
const alerts = [...taskOpsAlerts];

export const handlers = [
  // GET overview
  http.get("/api/v1/development/task-ops-overview", () => {
    return HttpResponse.json({
      code: 0,
      message: "success",
      data: { ...taskOpsOverview },
    });
  }),

  // GET instances
  http.get("/api/v1/development/task-ops-instances", ({ request }) => {
    const url = new URL(request.url);
    const status = url.searchParams.get("status") || "all";
    const keyword = url.searchParams.get("keyword") || "";
    let filtered = [...instances];
    if (status !== "all") {
      filtered = filtered.filter((i) => i.status === status);
    }
    if (keyword) {
      const kw = keyword.toLowerCase();
      filtered = filtered.filter(
        (i) =>
          i.taskName.toLowerCase().includes(kw) ||
          i.instanceId.toLowerCase().includes(kw) ||
          i.owner.toLowerCase().includes(kw) ||
          i.resourceGroup.toLowerCase().includes(kw),
      );
    }
    return HttpResponse.json({ code: 0, message: "success", data: filtered });
  }),

  // POST rerun instance
  http.post(
    "/api/v1/development/task-ops-instances/:id/rerun",
    ({ params }) => {
      const idx = instances.findIndex((i) => i.id === params.id);
      if (idx === -1)
        return HttpResponse.json(
          { code: 404, message: "实例不存在" },
          { status: 404 },
        );
      instances[idx] = {
        ...instances[idx],
        status: "running",
        retryCount: instances[idx].retryCount + 1,
        duration: "0分钟",
        errorMessage: "",
      };
      return HttpResponse.json({
        code: 0,
        message: "重跑已触发",
        data: instances[idx],
      });
    },
  ),

  // POST stop instance
  http.post("/api/v1/development/task-ops-instances/:id/stop", ({ params }) => {
    const idx = instances.findIndex((i) => i.id === params.id);
    if (idx === -1)
      return HttpResponse.json(
        { code: 404, message: "实例不存在" },
        { status: 404 },
      );
    instances[idx] = {
      ...instances[idx],
      status: "failed",
      endTime: new Date().toISOString().replace("T", " ").slice(0, 19),
      errorMessage: "用户手动终止",
    };
    return HttpResponse.json({
      code: 0,
      message: "实例已终止",
      data: instances[idx],
    });
  }),

  // GET logs
  http.get("/api/v1/development/task-ops-logs", ({ request }) => {
    const url = new URL(request.url);
    const instanceId = url.searchParams.get("instanceId");
    let logs = [...taskOpsLogs];
    if (instanceId) {
      logs = logs.filter((l) => l.instanceId === instanceId);
    }
    return HttpResponse.json({ code: 0, message: "success", data: logs });
  }),

  // GET recovery plans
  http.get("/api/v1/development/task-ops-recovery-plans", () => {
    return HttpResponse.json({
      code: 0,
      message: "success",
      data: [...recoveryPlans],
    });
  }),

  // PUT update recovery plan status
  http.put(
    "/api/v1/development/task-ops-recovery-plans/:id/status",
    async ({ params, request }) => {
      const idx = recoveryPlans.findIndex((p) => p.id === params.id);
      if (idx === -1)
        return HttpResponse.json(
          { code: 404, message: "恢复计划不存在" },
          { status: 404 },
        );
      const body = (await request.json()) as { status?: string };
      if (!body.status)
        return HttpResponse.json(
          { code: 400, message: "缺少status" },
          { status: 400 },
        );
      recoveryPlans[idx] = {
        ...recoveryPlans[idx],
        status: body.status as "open" | "reviewing" | "closed",
      };
      return HttpResponse.json({
        code: 0,
        message: "恢复计划状态已更新",
        data: recoveryPlans[idx],
      });
    },
  ),

  // GET alerts
  http.get("/api/v1/development/task-ops-alerts", () => {
    return HttpResponse.json({
      code: 0,
      message: "success",
      data: [...alerts],
    });
  }),

  // PUT update alert status
  http.put(
    "/api/v1/development/task-ops-alerts/:id/status",
    async ({ params, request }) => {
      const idx = alerts.findIndex((a) => a.id === params.id);
      if (idx === -1)
        return HttpResponse.json(
          { code: 404, message: "告警不存在" },
          { status: 404 },
        );
      const body = (await request.json()) as { status?: string };
      if (!body.status)
        return HttpResponse.json(
          { code: 400, message: "缺少status" },
          { status: 400 },
        );
      alerts[idx] = {
        ...alerts[idx],
        status: body.status as "enabled" | "paused",
      };
      return HttpResponse.json({
        code: 0,
        message: "告警状态已更新",
        data: alerts[idx],
      });
    },
  ),

  // GET queues
  http.get("/api/v1/development/task-ops-queues", () => {
    return HttpResponse.json({
      code: 0,
      message: "success",
      data: [...taskOpsQueues],
    });
  }),
];
