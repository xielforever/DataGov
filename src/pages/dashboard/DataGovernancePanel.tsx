import { useEffect, useState } from "react";
import {
  Database,
  FileCheck,
  ShieldCheck,
  CheckCircle2,
  TrendingUp,
  ClipboardList,
  Layers,
  CheckCheck,
  AlertTriangle,
} from "lucide-react";
import { fetchHomeGovernanceOverview } from "../../services/api";
import { CardSkeleton } from "../../components/common/Skeleton";
import toast from "react-hot-toast";
import type { GovernanceOverviewData } from "../../types/api";

type MetricConfig = {
  key: keyof GovernanceOverviewData;
  label: string;
  icon: React.ReactNode;
  color: string;
  bg: string;
  border: string;
  suffix?: string;
  format?: (v: number) => string;
};

const METRICS: MetricConfig[] = [
  {
    key: "totalRules",
    label: "治理规则总数",
    icon: <ShieldCheck className="w-5 h-5" />,
    color: "text-cyan-300",
    bg: "bg-cyan-500/10",
    border: "border-cyan-500/20",
  },
  {
    key: "activeRules",
    label: "已启用规则",
    icon: <CheckCircle2 className="w-5 h-5" />,
    color: "text-emerald-300",
    bg: "bg-emerald-500/10",
    border: "border-emerald-500/20",
  },
  {
    key: "complianceRate",
    label: "合规率",
    icon: <TrendingUp className="w-5 h-5" />,
    color: "text-blue-300",
    bg: "bg-blue-500/10",
    border: "border-blue-500/20",
    suffix: "%",
    format: (v) => v.toFixed(1),
  },
  {
    key: "reviewCount",
    label: "审核总数",
    icon: <ClipboardList className="w-5 h-5" />,
    color: "text-violet-300",
    bg: "bg-violet-500/10",
    border: "border-violet-500/20",
  },
  {
    key: "pendingReviews",
    label: "待审核",
    icon: <AlertTriangle className="w-5 h-5" />,
    color: "text-amber-300",
    bg: "bg-amber-500/10",
    border: "border-amber-500/20",
  },
  {
    key: "domainCount",
    label: "业务域数量",
    icon: <Layers className="w-5 h-5" />,
    color: "text-pink-300",
    bg: "bg-pink-500/10",
    border: "border-pink-500/20",
  },
  {
    key: "issuesResolved",
    label: "已解决问题数",
    icon: <CheckCheck className="w-5 h-5" />,
    color: "text-green-300",
    bg: "bg-green-500/10",
    border: "border-green-500/20",
  },
  {
    key: "resolvedRate",
    label: "问题解决率",
    icon: <Database className="w-5 h-5" />,
    color: "text-indigo-300",
    bg: "bg-indigo-500/10",
    border: "border-indigo-500/20",
    suffix: "%",
    format: (v) => v.toFixed(1),
  },
];

export default function DataGovernancePanel() {
  const [data, setData] = useState<GovernanceOverviewData | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let canceled = false;
    const load = async () => {
      try {
        const result = await fetchHomeGovernanceOverview();
        if (!canceled) setData(result);
      } catch (err) {
        if (!canceled) {
          toast.error(err instanceof Error ? err.message : "加载治理概览失败");
        }
      } finally {
        if (!canceled) setLoading(false);
      }
    };
    load();
    return () => {
      canceled = true;
    };
  }, []);

  return (
    <div className="hidden lg:flex flex-col justify-between p-12 relative h-full w-full max-w-2xl text-white mx-auto">
      {/* 顶部企业标志 */}
      <div className="z-10 flex items-center justify-start gap-3 pl-8">
        <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-gradient-to-br from-cyan-500 via-indigo-600 to-violet-600 shadow-xl shadow-cyan-500/30">
          <svg
            className="w-6 h-6 text-white"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2.5"
          >
            <rect x="2" y="2" width="20" height="8" rx="2" />
            <rect x="2" y="14" width="20" height="8" rx="2" />
            <line x1="6" y1="6" x2="6.01" y2="6" />
            <line x1="6" y1="18" x2="6.01" y2="18" />
          </svg>
        </div>
        <div className="flex items-center">
          <span className="text-xl font-bold tracking-wider bg-gradient-to-r from-white via-slate-200 to-cyan-300 bg-clip-text text-transparent">
            DGP-Studio
          </span>
          <span className="ml-2 text-xs font-semibold px-2 py-0.5 rounded-full bg-cyan-500/10 text-cyan-300 border border-cyan-500/20">
            企业版v3.2
          </span>
        </div>
      </div>

      {/* 中间数据治理概览 */}
      <div className="z-10 relative flex-1 flex flex-col justify-center my-8">
        <div className="mb-8 text-left pl-8">
          <h2 className="text-2xl font-bold text-white mb-2 tracking-wide">
            数据治理概览
          </h2>
          <p className="text-sm text-slate-400">
            全平台治理规则、合规与问题解决实时态势
          </p>
        </div>

        {loading ? (
          <div className="grid grid-cols-2 gap-4 px-8">
            {Array.from({ length: 8 }).map((_, i) => (
              <CardSkeleton key={i} />
            ))}
          </div>
        ) : data ? (
          <div className="grid grid-cols-2 gap-4 px-8">
            {METRICS.map((metric) => {
              const raw = data[metric.key];
              const value = typeof raw === "number" ? raw : 0;
              const display = metric.format
                ? metric.format(value)
                : value.toLocaleString();
              return (
                <div
                  key={metric.key}
                  className={`${metric.bg} ${metric.border} border rounded-xl p-5 backdrop-blur-sm transition-all hover:scale-[1.02] hover:shadow-lg`}
                >
                  <div className="flex items-center justify-between mb-3">
                    <div
                      className={`w-10 h-10 rounded-lg ${metric.bg} flex items-center justify-center ${metric.color}`}
                    >
                      {metric.icon}
                    </div>
                  </div>
                  <p
                    className={`text-2xl font-bold ${metric.color} tabular-nums`}
                  >
                    {display}
                    {metric.suffix || ""}
                  </p>
                  <p className="text-slate-400 text-sm mt-1">{metric.label}</p>
                </div>
              );
            })}
          </div>
        ) : null}
      </div>

      {/* 底部信息 */}
      <div className="z-10 bg-slate-900/30 border border-white/5 backdrop-blur-md px-6 py-4 rounded-2xl flex items-center justify-between text-sm text-slate-400">
        <span>构建可信、可视、可用、可管的数据资产体系</span>
        <div className="flex gap-1">
          <div className="h-1.5 w-6 rounded-full bg-cyan-400" />
          <div className="h-1.5 w-1.5 rounded-full bg-white/20" />
        </div>
      </div>
    </div>
  );
}
