// 数据源共享配置：类型、图标、默认端口、环境选项、字段元数据。
// 被列表页（DataSource.tsx）与新建弹窗（CreateDataSourceModal.tsx）共用，
// 避免两处各自维护导致不一致。

import type { LucideIcon } from "lucide-react";
import { Activity, BarChart3, CircleDot, Database, HardDrive, MessageSquare, Search, Server, Zap } from "lucide-react";

export type DataSourceType =
  | "MySQL"
  | "PostgreSQL"
  | "Hive"
  | "Kafka"
  | "ClickHouse"
  | "MongoDB"
  | "Oracle"
  | "Redis"
  | "Elasticsearch"
  | "Doris";

// 数据源类型 → 图标 + 渐变色配置
export const TYPE_ICONS: Record<DataSourceType, { Icon: LucideIcon; color: string; bg: string }> = {
  MySQL: { Icon: Database, color: "from-blue-400 to-cyan-500", bg: "from-blue-500/20 to-cyan-500/10" },
  PostgreSQL: { Icon: Server, color: "from-indigo-400 to-blue-500", bg: "from-indigo-500/20 to-blue-500/10" },
  Hive: { Icon: HardDrive, color: "from-amber-400 to-yellow-500", bg: "from-amber-500/20 to-yellow-500/10" },
  Kafka: { Icon: MessageSquare, color: "from-slate-400 to-slate-600", bg: "from-slate-500/20 to-slate-600/10" },
  ClickHouse: { Icon: BarChart3, color: "from-yellow-400 to-orange-500", bg: "from-yellow-500/20 to-orange-500/10" },
  MongoDB: { Icon: CircleDot, color: "from-green-400 to-emerald-500", bg: "from-green-500/20 to-emerald-500/10" },
  Oracle: { Icon: Database, color: "from-red-400 to-rose-500", bg: "from-red-500/20 to-rose-500/10" },
  Redis: { Icon: Zap, color: "from-red-500 to-pink-600", bg: "from-red-500/20 to-pink-600/10" },
  Elasticsearch: { Icon: Search, color: "from-teal-400 to-cyan-500", bg: "from-teal-500/20 to-cyan-500/10" },
  Doris: { Icon: Activity, color: "from-purple-400 to-fuchsia-500", bg: "from-purple-500/20 to-fuchsia-500/10" },
};

// 数据源类型默认端口（新建表单预填）
export const DEFAULT_PORTS: Record<DataSourceType, number> = {
  MySQL: 3306,
  PostgreSQL: 5432,
  Oracle: 1521,
  Hive: 10000,
  Kafka: 9092,
  ClickHouse: 8123,
  MongoDB: 27017,
  Redis: 6379,
  Elasticsearch: 9200,
  Doris: 9030,
};

// 环境选项（避开历史 env 类型里的乱码 "开"，仅用完整值）
export const ENV_OPTIONS = ["生产", "预发", "测试"] as const;
export type DataSourceEnv = (typeof ENV_OPTIONS)[number];

// 是否需要数据库/库名字段。Kafka 是 broker、Redis 是单实例，无 database 概念。
export const NEEDS_DATABASE: Record<DataSourceType, boolean> = {
  MySQL: true,
  PostgreSQL: true,
  Oracle: true,
  Hive: true,
  ClickHouse: true,
  MongoDB: true,
  Elasticsearch: true,
  Doris: true,
  Kafka: false,
  Redis: false,
};

// 数据库字段的差异化标签与 placeholder
export const DATABASE_FIELD: Partial<Record<DataSourceType, { label: string; placeholder: string }>> = {
  Elasticsearch: { label: "集群/索引", placeholder: "如 cluster_a" },
  MongoDB: { label: "数据库", placeholder: "如 content_db" },
  Kafka: { label: "Topic 前缀", placeholder: "选填，如 datagov_" },
};

export const databaseFieldLabel = (type: DataSourceType): string =>
  DATABASE_FIELD[type]?.label ?? "数据库";

export const databaseFieldPlaceholder = (type: DataSourceType): string =>
  DATABASE_FIELD[type]?.placeholder ?? "如 ecommerce_order";
