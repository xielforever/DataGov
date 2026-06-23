// 共享日志筛选条（关键字 + N 个下拉 + 筛选按钮）。
// 抽自 AuditLog/OperationLog 两页的结构重复。下拉选项由调用方通过 filters 数组注入，
// 适配两页不同的 result/risk 枚举（如 AuditLog 的 allowed/blocked vs OperationLog 的 success/failed）。

import { Search } from "lucide-react";

export interface FilterSelect {
  value: string;
  onChange: (v: string) => void;
  options: Array<{ value: string; label: string }>;
}

export function LogFilterBar({
  keyword, onKeywordChange, onSearch, placeholder, filters,
}: {
  keyword: string;
  onKeywordChange: (v: string) => void;
  onSearch: () => void;
  placeholder: string;
  filters: FilterSelect[];
}) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <div className="relative flex-1 min-w-[200px]">
        <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-slate-500" />
        <input
          value={keyword}
          onChange={(e) => onKeywordChange(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter") onSearch(); }}
          placeholder={placeholder}
          className="w-full rounded-lg border border-slate-700 bg-slate-900 py-2 pl-9 pr-3 text-sm text-white placeholder:text-slate-500 focus:border-cyan-500 focus:outline-none"
        />
      </div>
      {filters.map((f, i) => (
        <select
          key={i}
          value={f.value}
          onChange={(e) => f.onChange(e.target.value)}
          className="rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-300 focus:border-cyan-500 focus:outline-none"
        >
          {f.options.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>
      ))}
      <button
        onClick={onSearch}
        className="rounded-lg bg-cyan-500/20 px-4 py-2 text-sm text-cyan-300 hover:bg-cyan-500/30"
      >
        筛选
      </button>
    </div>
  );
}
