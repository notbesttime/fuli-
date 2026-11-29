"use client";

import { useEffect, useMemo, useState } from "react";
import { DatePicker, Segmented, Skeleton, Table, Tag } from "antd";
import type { Dayjs } from "dayjs";

import { fetchTokenUsage, type TokenUsageRange } from "@/services/api/token-usage";
import { useConsolePreferences } from "@/stores/use-console-preferences";
import { useUserStore } from "@/stores/use-user-store";

type DailyPoint = { date: string; calls: number; inputTokens: number; outputTokens: number; cacheTokens: number; credits: number };
type ModelPoint = { model: string; calls: number; inputTokens: number; outputTokens: number; cacheTokens: number; credits: number };
type Analytics = {
    calls: number; inputTokens: number; outputTokens: number; cacheTokens: number; totalTokens: number;
    avgRpm: number; avgTpm: number; daily?: DailyPoint[]; byModel?: ModelPoint[];
};

const RANGE_OPTIONS: Array<{ label: string; value: TokenUsageRange }> = [
    { label: "今日", value: "today" },
    { label: "24h", value: "24h" },
    { label: "7 天", value: "7d" },
    { label: "30 天", value: "30d" },
    { label: "自定义", value: "custom" },
];

const formatNumber = (value: number) => Math.round(value).toLocaleString("zh-CN");
const formatFloat = (value: number) => value.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
const totalOf = (point: { inputTokens: number; outputTokens: number }) => point.inputTokens + point.outputTokens;

export function AnalyticsCharts() {
    const locale = useConsolePreferences((state) => state.locale);
    const token = useUserStore((state) => state.token);
    const zh = locale === "zh-CN";
    const [range, setRange] = useState<TokenUsageRange>("7d");
    const [dates, setDates] = useState<[Dayjs, Dayjs] | null>(null);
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

    const daily = data?.daily || [];
    const models = useMemo(() => [...(data?.byModel || [])].sort((a, b) => totalOf(b) - totalOf(a)), [data]);
    const maxDaily = Math.max(1, ...daily.map((item) => totalOf(item)));
    const totalModelTokens = models.reduce((sum, item) => sum + totalOf(item), 0) || 1;
    const maxModelTokens = Math.max(1, ...models.map((item) => totalOf(item)));

    const cards = [
        { label: zh ? "总数" : "Calls", value: formatNumber(data?.calls || 0), hint: zh ? "统计计数" : "requests" },
        { label: zh ? "总额度" : "Credits", value: "¥" + formatFloat(models.reduce((sum, item) => sum + item.credits, 0)), hint: zh ? "统计额度" : "spent" },
        { label: zh ? "总 Token 数" : "Total tokens", value: formatNumber(data?.totalTokens || 0), hint: `输入 ${formatNumber(data?.inputTokens || 0)} · 输出 ${formatNumber(data?.outputTokens || 0)} · 缓存 ${formatNumber(data?.cacheTokens || 0)}` },
        { label: zh ? "平均 RPM" : "Avg RPM", value: formatFloat(data?.avgRpm || 0), hint: zh ? "每分钟请求数" : "requests/min" },
        { label: zh ? "平均 TPM" : "Avg TPM", value: formatFloat(data?.avgTpm || 0), hint: zh ? "每分钟 Token 数" : "tokens/min" },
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
                            <div className="mt-2 text-2xl font-semibold tabular-nums">{card.value}</div>
                        )}
                        <div className="mt-1 text-xs text-muted-foreground">{card.hint}</div>
                    </div>
                ))}
            </div>

            <div className="grid gap-5 2xl:grid-cols-2">
                <div className="overflow-hidden rounded-xl border bg-card">
                    <div className="flex items-center justify-between border-b p-4"><h2 className="m-0 text-sm font-semibold">{zh ? "消耗与调用趋势" : "Usage trend"}</h2></div>
                    <div className="p-4">
                        {loading && !data ? <Skeleton active /> : daily.length === 0 ? (
                            <div className="py-10 text-center text-sm text-muted-foreground">{zh ? "该时间段暂无数据" : "No data"}</div>
                        ) : (
                            <div className="flex h-52 items-end gap-1">
                                {daily.map((item) => (
                                    <div key={item.date} className="group flex min-w-0 flex-1 flex-col items-center justify-end gap-1" title={`${item.date} · ${formatNumber(totalOf(item))} tokens · ${item.calls} 次`}>
                                        <div className="w-full rounded-t bg-primary/70 transition group-hover:bg-primary" style={{ height: `${Math.max(2, (totalOf(item) / maxDaily) * 100)}%` }} />
                                        <span className="max-w-full -rotate-45 truncate text-[10px] text-muted-foreground">{item.date.slice(5)}</span>
                                    </div>
                                ))}
                            </div>
                        )}
                    </div>
                </div>

                <div className="overflow-hidden rounded-xl border bg-card">
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b p-4">
                        <h2 className="m-0 text-sm font-semibold">{zh ? "模型用量分析" : "Model usage"}</h2>
                        <Segmented size="small" value={modelView} onChange={(value) => setModelView(value as "share" | "rank")} options={[{ label: zh ? "占比" : "Share", value: "share" }, { label: zh ? "排行" : "Rank", value: "rank" }]} />
                    </div>
                    <div className="space-y-2 p-4">
                        {loading && !data ? <Skeleton active /> : models.length === 0 ? (
                            <div className="py-10 text-center text-sm text-muted-foreground">{zh ? "该时间段暂无数据" : "No data"}</div>
                        ) : models.slice(0, 8).map((item, index) => {
                            const tokens = totalOf(item);
                            const share = (tokens / totalModelTokens) * 100;
                            return (
                                <div key={item.model} className="text-xs">
                                    <div className="mb-1 flex items-center justify-between gap-2">
                                        <span className="truncate font-mono" title={item.model}>{modelView === "rank" ? `${index + 1}. ` : ""}{item.model}</span>
                                        <span className="shrink-0 tabular-nums text-muted-foreground">{modelView === "share" ? share.toFixed(1) + "%" : formatNumber(tokens)}</span>
                                    </div>
                                    <div className="h-2 rounded-full bg-muted">
                                        <div className="h-2 rounded-full bg-primary" style={{ width: `${Math.max(2, (tokens / maxModelTokens) * 100)}%` }} />
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                </div>
            </div>

            <div className="overflow-hidden rounded-xl border bg-card">
                <h2 className="border-b p-4 text-sm font-semibold">{zh ? "每日明细" : "Daily details"}</h2>
                <Table<DailyPoint>
                    size="small"
                    rowKey="date"
                    pagination={false}
                    dataSource={daily}
                    columns={[
                        { title: zh ? "日期" : "Date", dataIndex: "date", width: 140 },
                        { title: zh ? "调用次数" : "Calls", dataIndex: "calls", width: 120, render: (value: number) => formatNumber(value) },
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
                        { title: zh ? "占比" : "Share", key: "share", width: 90, render: (_, item) => <Tag>{((totalOf(item) / totalModelTokens) * 100).toFixed(1)}%</Tag> },
                    ]}
                />
            </div>
        </section>
    );
}
