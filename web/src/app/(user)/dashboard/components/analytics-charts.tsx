"use client";

import { useEffect, useMemo, useState } from "react";
import { DatePicker, Segmented, Skeleton, Table, Tag } from "antd";
import dayjs from "dayjs";

import { useAnimatedNumber } from "@/hooks/use-animated-number";
import { fetchTokenUsage, type TokenUsageRange } from "@/services/api/token-usage";
import { useConsolePreferences } from "@/stores/use-console-preferences";
import { useUserStore } from "@/stores/use-user-store";

type DailyPoint = { date: string; calls: number; inputTokens: number; outputTokens: number; cacheTokens: number; credits: number };
type ModelPoint = { model: string; calls: number; inputTokens: number; outputTokens: number; cacheTokens: number; credits: number };
type Analytics = {
    calls: number; inputTokens: number; outputTokens: number; cacheTokens: number; totalTokens: number;
    avgRpm: number; avgTpm: number; from?: string; to?: string;
    daily?: DailyPoint[]; byModel?: ModelPoint[];
};

const RANGE_OPTIONS: Array<{ label: string; value: TokenUsageRange }> = [
    { label: "今日", value: "today" },
    { label: "24h", value: "24h" },
    { label: "7 天", value: "7d" },
    { label: "30 天", value: "30d" },
    { label: "自定义", value: "custom" },
];

const PIE_COLORS = ["#3b82f6", "#22c55e", "#a855f7", "#f59e0b", "#ec4899", "#06b6d4", "#ef4444", "#84cc16"];
const formatNumber = (value: number) => Math.round(value).toLocaleString("zh-CN");
const formatFloat = (value: number) => value.toLocaleString("zh-CN", { maximumFractionDigits: 4 });
const totalOf = (point: { inputTokens: number; outputTokens: number }) => point.inputTokens + point.outputTokens;

function AnimatedNumber({ value, prefix = "", suffix = "", duration = 700 }: { value: number; prefix?: string; suffix?: string; duration?: number }) {
    const animated = useAnimatedNumber(value, duration);
    return <span>{prefix}{formatFloat(animated)}{suffix}</span>;
}

function AnimatedInteger({ value }: { value: number }) {
    const animated = useAnimatedNumber(value);
    return <span>{formatNumber(animated)}</span>;
}

function ModelPie({ models }: { models: ModelPoint[] }) {
    const [mounted, setMounted] = useState(false);
    useEffect(() => { const timer = window.setTimeout(() => setMounted(true), 30); return () => window.clearTimeout(timer); }, []);
    const total = models.reduce((sum, item) => sum + totalOf(item), 0) || 1;
    const radius = 45;
    const circumference = 2 * Math.PI * radius;
    let offset = 0;
    const slices = models.slice(0, 8).map((item, index) => {
        const length = (totalOf(item) / total) * circumference;
        const slice = { item, color: PIE_COLORS[index % PIE_COLORS.length], length, offset };
        offset += length;
        return slice;
    });
    return (
        <div className="flex flex-wrap items-center gap-5">
            <svg viewBox="0 0 120 120" className="size-40 shrink-0">
                <g transform="rotate(-90 60 60)">
                    {slices.map((slice) => (
                        <circle
                            key={slice.item.model}
                            cx={60} cy={60} r={radius} fill="none"
                            stroke={slice.color} strokeWidth={18}
                            strokeDasharray={mounted ? `${slice.length} ${circumference - slice.length}` : `0 ${circumference}`}
                            strokeDashoffset={-slice.offset}
                            style={{ transition: "stroke-dasharray .8s ease" }}
                        />
                    ))}
                </g>
            </svg>
            <div className="min-w-0 flex-1 space-y-1.5">
                {slices.map((slice) => (
                    <div key={slice.item.model} className="flex items-center justify-between gap-2 text-xs">
                        <span className="flex min-w-0 items-center gap-1.5">
                            <i className="size-2.5 shrink-0 rounded-full" style={{ background: slice.color }} />
                            <span className="truncate font-mono" title={slice.item.model}>{slice.item.model}</span>
                        </span>
                        <span className="shrink-0 tabular-nums text-muted-foreground">{formatNumber(totalOf(slice.item))} tokens / ¥{formatFloat(slice.item.credits)}</span>
                    </div>
                ))}
            </div>
        </div>
    );
}

function ModelBars({ models }: { models: ModelPoint[] }) {
    const [mounted, setMounted] = useState(false);
    useEffect(() => { const timer = window.setTimeout(() => setMounted(true), 30); return () => window.clearTimeout(timer); }, []);
    const max = Math.max(1, ...models.map((item) => totalOf(item)));
    return (
        <div className="space-y-2.5">
            {models.slice(0, 8).map((item, index) => {
                const color = PIE_COLORS[index % PIE_COLORS.length];
                return (
                    <div key={item.model} className="text-xs">
                        <div className="mb-1 flex items-center justify-between gap-2">
                            <span className="truncate font-mono" title={item.model}>{item.model}</span>
                            <span className="shrink-0 tabular-nums text-muted-foreground">{formatNumber(totalOf(item))} tokens / ¥{formatFloat(item.credits)}</span>
                        </div>
                        <div className="h-3 rounded-full bg-muted">
                            <div
                                className="h-3 rounded-full"
                                style={{ width: mounted ? `${Math.max(2, (totalOf(item) / max) * 100)}%` : "0%", background: color, transition: "width .8s cubic-bezier(.22,1,.36,1)" }}
                            />
                        </div>
                    </div>
                );
            })}
        </div>
    );
}

export function AnalyticsCharts() {
    const locale = useConsolePreferences((state) => state.locale);
    const token = useUserStore((state) => state.token);
    const zh = locale === "zh-CN";
    const [range, setRange] = useState<TokenUsageRange>("7d");
    const [dates, setDates] = useState<[dayjs.Dayjs, dayjs.Dayjs] | null>(null);
    const [data, setData] = useState<Analytics | null>(null);
    const [loading, setLoading] = useState(false);
    const [modelView, setModelView] = useState<"share" | "rank">("share");

    useEffect(() => {
        if (!token) return;
        let alive = true;
        setLoading(true);
        fetchTokenUsage(token, range, dates?.[0].format("YYYY-MM-DD"), dates?.[1].format("YYYY-MM-DD"))
            .then((result) => { if (alive) setData(result as Analytics); })
            .catch(() => { if (alive) setData(null); })
            .finally(() => { if (alive) setLoading(false); });
        return () => { alive = false; };
    }, [token, range, dates]);

    const models = useMemo(() => [...(data?.byModel || [])].sort((a, b) => totalOf(b) - totalOf(a)), [data]);

    // 每日明细补齐区间内没有调用的日期
    const dailyRows = useMemo(() => {
        const map = new Map((data?.daily || []).map((item) => [item.date, item]));
        const start = data?.from ? dayjs(data.from).format("YYYY-MM-DD") : "";
        const end = data?.to ? dayjs(data.to).subtract(1, "millisecond").format("YYYY-MM-DD") : "";
        if (!start || !end) return data?.daily || [];
        const rows: DailyPoint[] = [];
        let cursor = dayjs(start);
        const last = dayjs(end);
        let guard = 0;
        while ((cursor.isBefore(last) || cursor.isSame(last)) && guard < 400) {
            const key = cursor.format("YYYY-MM-DD");
            rows.push(map.get(key) || { date: key, calls: 0, inputTokens: 0, outputTokens: 0, cacheTokens: 0, credits: 0 });
            cursor = cursor.add(1, "day");
            guard += 1;
        }
        return rows.reverse();
    }, [data]);

    const cards = [
        { label: zh ? "总数" : "Calls", node: <AnimatedInteger value={data?.calls || 0} />, hint: zh ? "统计计数" : "requests" },
        { label: zh ? "总额度" : "Credits", node: <AnimatedNumber value={models.reduce((sum, item) => sum + item.credits, 0)} prefix="¥" />, hint: zh ? "统计额度" : "spent" },
        { label: zh ? "总 Token 数" : "Total tokens", node: <AnimatedInteger value={data?.totalTokens || 0} />, hint: `输入 ${formatNumber(data?.inputTokens || 0)} · 输出 ${formatNumber(data?.outputTokens || 0)} · 缓存 ${formatNumber(data?.cacheTokens || 0)}` },
        { label: zh ? "平均 RPM" : "Avg RPM", node: <AnimatedNumber value={data?.avgRpm || 0} />, hint: zh ? "每分钟请求数" : "requests/min" },
        { label: zh ? "平均 TPM" : "Avg TPM", node: <AnimatedNumber value={data?.avgTpm || 0} />, hint: zh ? "每分钟 Token 数" : "tokens/min" },
    ];

    return (
        <section className="space-y-5" aria-label={zh ? "数据看板" : "Analytics"}>
            <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="m-0 text-sm text-muted-foreground">{zh ? "统计范围：" : "Range: "}
                    {range === "custom" && dates ? `${dates[0].format("YYYY-MM-DD")} ~ ${dates[1].format("YYYY-MM-DD")}` : RANGE_OPTIONS.find((item) => item.value === range)?.label}
                </p>
                <div className="flex flex-wrap items-center gap-2">
                    <Segmented size="small" value={range} onChange={(value) => setRange(value as TokenUsageRange)} options={RANGE_OPTIONS} />
                    {range === "custom" ? (
                        <DatePicker.RangePicker size="small" allowClear value={dates} onChange={(value) => setDates(value && value[0] && value[1] ? [value[0], value[1]] : null)} />
                    ) : null}
                </div>
            </div>

            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
                {cards.map((card) => (
                    <div key={card.label} className="rounded-xl border bg-card p-4">
                        <div className="text-xs text-muted-foreground">{card.label}</div>
                        {loading && !data ? <Skeleton active paragraph={false} className="mt-2" /> : (
                            <div className="mt-2 text-2xl font-semibold tabular-nums">{card.node}</div>
                        )}
                        <div className="mt-1 text-xs text-muted-foreground">{card.hint}</div>
                    </div>
                ))}
            </div>

            <div className="overflow-hidden rounded-xl border bg-card">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b p-4">
                    <h2 className="m-0 text-sm font-semibold">{zh ? "模型用量分析" : "Model usage"}</h2>
                    <Segmented size="small" value={modelView} onChange={(value) => setModelView(value as "share" | "rank")} options={[{ label: zh ? "占比" : "Share", value: "share" }, { label: zh ? "排行" : "Rank", value: "rank" }]} />
                </div>
                <div className="p-4">
                    {loading && !data ? <Skeleton active /> : models.length === 0 ? (
                        <div className="py-10 text-center text-sm text-muted-foreground">{zh ? "该时间段暂无数据" : "No data"}</div>
                    ) : modelView === "share" ? <ModelPie models={models} /> : <ModelBars models={models} />}
                </div>
            </div>

            <div className="overflow-hidden rounded-xl border bg-card">
                <h2 className="border-b p-4 text-sm font-semibold">{zh ? "每日明细" : "Daily details"}</h2>
                <Table<DailyPoint>
                    size="small"
                    rowKey="date"
                    pagination={{ pageSize: 15, hideOnSinglePage: true }}
                    dataSource={dailyRows}
                    columns={[
                        { title: zh ? "日期" : "Date", dataIndex: "date", width: 130 },
                        { title: zh ? "调用次数" : "Calls", dataIndex: "calls", width: 110, render: (value: number) => formatNumber(value) },
                        { title: zh ? "输入 Token" : "Input", dataIndex: "inputTokens", render: (value: number) => formatNumber(value) },
                        { title: zh ? "输出 Token" : "Output", dataIndex: "outputTokens", render: (value: number) => formatNumber(value) },
                        { title: zh ? "缓存 Token" : "Cache", dataIndex: "cacheTokens", render: (value: number) => formatNumber(value) },
                        { title: zh ? "合计 Token" : "Total", key: "total", render: (_, item) => formatNumber(totalOf(item)) },
                        { title: zh ? "算力" : "Credits", dataIndex: "credits", render: (value: number) => formatFloat(value) },
                    ]}
                />
            </div>

            <div className="overflow-hidden rounded-xl border bg-card">
                <h2 className="border-b p-4 text-sm font-semibold">{zh ? "模型明细" : "Model details"}</h2>
                <Table<ModelPoint>
                    size="small"
                    rowKey="model"
                    pagination={false}
                    dataSource={models}
                    columns={[
                        { title: zh ? "模型" : "Model", dataIndex: "model", render: (value: string) => <span className="font-mono text-xs">{value}</span> },
                        { title: zh ? "调用次数" : "Calls", dataIndex: "calls", width: 110, render: (value: number) => formatNumber(value) },
                        { title: zh ? "输入 Token" : "Input", dataIndex: "inputTokens", render: (value: number) => formatNumber(value) },
                        { title: zh ? "输出 Token" : "Output", dataIndex: "outputTokens", render: (value: number) => formatNumber(value) },
                        { title: zh ? "缓存 Token" : "Cache", dataIndex: "cacheTokens", render: (value: number) => formatNumber(value) },
                        { title: zh ? "合计 Token" : "Total", key: "total", render: (_, item) => formatNumber(totalOf(item)) },
                        { title: zh ? "算力" : "Credits", dataIndex: "credits", render: (value: number) => formatFloat(value) },
                        { title: zh ? "占比" : "Share", key: "share", width: 90, render: (_, item) => <Tag>{((totalOf(item) / (models.reduce((sum, entry) => sum + totalOf(entry), 0) || 1)) * 100).toFixed(1)}%</Tag> },
                    ]}
                />
            </div>
        </section>
    );
}
