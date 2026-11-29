"use client";

/*
 * 原始布局保持不变：三张小卡 → 趋势图 + 模型分布（VChart）→ 每日明细 + 模型明细。
 * 仅增强：顶部 Token 统计（今日/24h/7天/30天/自定义）驱动整板数据。
 */
import dynamic from "next/dynamic";
import { useEffect, useMemo, useState } from "react";
import { BarChart3, ChartPie } from "lucide-react";
import { Empty, Segmented, Skeleton, Table, Tag } from "antd";
import dayjs from "dayjs";

import type { CreditOverview } from "@/services/api/credits";
import { fetchTokenUsage, type TokenUsage, type TokenUsageRange } from "@/services/api/token-usage";
import { useConsolePreferences } from "@/stores/use-console-preferences";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";
import { creditChartSpecs } from "./chart-specs";
import { TokenStatsPanel } from "./token-stats-panel";

const VChart = dynamic(() => import("@visactor/react-vchart").then((module) => module.VChart), { ssr: false, loading: () => <Skeleton active paragraph={false} /> });
const option = { autoFit: true, mode: "desktop-browser" as const };

export function AnalyticsCharts() {
    const locale = useConsolePreferences((state) => state.locale);
    const dark = useThemeStore((state) => state.theme === "dark");
    const token = useUserStore((state) => state.token);
    const zh = locale === "zh-CN";
    const [metric, setMetric] = useState<"spent" | "calls">("spent");
    const [trendType, setTrendType] = useState<"area" | "bar">("area");
    const [modelType, setModelType] = useState<"pie" | "bar">("pie");
    const [range, setRange] = useState<TokenUsageRange>("7d");
    const [dates, setDates] = useState<[dayjs.Dayjs, dayjs.Dayjs] | null>(null);
    const [tokenData, setTokenData] = useState<TokenUsage | null>(null);
    const [tokenLoading, setTokenLoading] = useState(false);

    useEffect(() => {
        if (!token) return;
        let alive = true;
        setTokenLoading(true);
        fetchTokenUsage(token, range, dates?.[0].format("YYYY-MM-DD"), dates?.[1].format("YYYY-MM-DD"))
            .then((result) => { if (alive) setTokenData(result); })
            .catch(() => { if (alive) setTokenData(null); })
            .finally(() => { if (alive) setTokenLoading(false); });
        return () => { alive = false; };
    }, [token, range, dates]);

    // 用所选范围的数据合成 CreditOverview，保持原有图表结构。
    const data = useMemo<CreditOverview | null>(() => {
        if (!tokenData) return null;
        return {
            balance: 0,
            todaySpent: 0,
            todayCalls: 0,
            totalSpent: tokenData.byModel?.reduce((sum, item) => sum + item.credits, 0) || 0,
            totalCalls: tokenData.calls,
            dailySpending: (tokenData.daily || []).map((item) => ({ date: item.date, spent: item.credits, calls: item.calls })),
            modelSpending: (tokenData.byModel || []).map((item) => ({ model: item.model, spent: item.inputTokens + item.outputTokens, calls: item.calls })),
            recentCreditLogs: [],
        };
    }, [tokenData]);

    const specs = useMemo(() => data ? creditChartSpecs(data, metric, trendType, modelType, locale, dark) : null, [data, metric, trendType, modelType, locale, dark]);
    const format = (value: number) => value.toLocaleString(locale, { maximumFractionDigits: 6 });
    const daily = useMemo(() => {
        const list = data?.dailySpending || [];
        const from = tokenData?.from;
        const to = tokenData?.to;
        if (!from || !to) return list;
        const map = new Map(list.map((item) => [item.date, item]));
        const start = dayjs(from);
        const end = dayjs(to).subtract(1, "millisecond");
        const rows: { date: string; spent: number; calls: number }[] = [];
        let cursor = start;
        let guard = 0;
        while ((cursor.isBefore(end) || cursor.isSame(end)) && guard < 400) {
            const key = cursor.format("YYYY-MM-DD");
            rows.push(map.get(key) || { date: key, spent: 0, calls: 0 });
            cursor = cursor.add(1, "day");
            guard += 1;
        }
        return rows.reverse();
    }, [data, tokenData]);
    const models = data?.modelSpending || [];
    const totalSpent = daily.reduce((sum, item) => sum + item.spent, 0);
    const totalCalls = daily.reduce((sum, item) => sum + item.calls, 0);

    return (
        <section className="space-y-5" aria-label={zh ? "数据看板" : "Analytics"}>
            <TokenStatsPanel
                creditsSpent={tokenData?.byModel?.reduce((sum, item) => sum + item.credits, 0) || 0}
                range={range}
                onRangeChange={setRange}
                dates={dates}
                onDatesChange={setDates}
                data={tokenData}
                loading={tokenLoading}
            />

            <div className="flex flex-wrap items-center justify-between gap-3">
                <p className="text-sm text-muted-foreground">{zh ? "消耗与调用趋势、模型占比和排行" : "Usage trends, model share and ranking"}</p>
            </div>

            <div className="grid gap-5 2xl:grid-cols-2">
                <div className="min-w-0 overflow-hidden rounded-xl border bg-card">
                    <div className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
                        <h2 className="flex items-center gap-2 text-sm font-semibold"><BarChart3 className="size-4" />{zh ? "消耗与调用趋势" : "Usage trend"}</h2>
                        <Segmented size="small" value={trendType} onChange={(value) => setTrendType(value as "area" | "bar")} options={[{ label: zh ? "面积" : "Area", value: "area" }, { label: zh ? "柱状" : "Bar", value: "bar" }]} />
                    </div>
                    <div className="h-80 p-3" role="img" aria-label={zh ? "所选范围的每日消耗或调用趋势，下方表格提供完整数据" : "Trend for selected range; exact values in table below"}>
                        {specs ? <VChart spec={specs.trend} option={option} /> : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} />}
                    </div>
                </div>
                <div className="min-w-0 overflow-hidden rounded-xl border bg-card">
                    <div className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
                        <h2 className="flex items-center gap-2 text-sm font-semibold"><ChartPie className="size-4" />{zh ? "模型用量分析" : "Model usage"}</h2>
                        <Segmented size="small" value={modelType} onChange={(value) => setModelType(value as "pie" | "bar")} options={[{ label: zh ? "占比" : "Share", value: "pie" }, { label: zh ? "排行" : "Rank", value: "bar" }]} />
                    </div>
                    <div className="flex h-80 items-center justify-center p-3" role="img" aria-label={zh ? "所选范围的模型分布，下方表格提供完整数据" : "Model distribution for selected range; exact values in table below"}>
                        {specs ? <VChart spec={specs.model} option={option} /> : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} />}
                    </div>
                </div>
            </div>

            <div className="overflow-hidden rounded-xl border bg-card">
                <h2 className="border-b p-4 text-sm font-semibold">{zh ? "每日明细" : "Daily details"}</h2>
                <Table
                    size="small"
                    rowKey="date"
                    pagination={{ pageSize: 15, hideOnSinglePage: true }}
                    dataSource={daily}
                    columns={[
                        { title: zh ? "日期" : "Date", dataIndex: "date", width: 130 },
                        { title: zh ? "调用次数" : "Calls", dataIndex: "calls", width: 110, render: (value: number) => format(value) },
                        { title: zh ? "消耗算力点" : "Credits", dataIndex: "spent", render: (value: number) => format(value) },
                    ]}
                />
            </div>

            <div className="overflow-hidden rounded-xl border bg-card">
                <h2 className="border-b p-4 text-sm font-semibold">{zh ? "模型明细" : "Model details"}</h2>
                <Table
                    size="small"
                    rowKey="model"
                    pagination={false}
                    dataSource={models}
                    columns={[
                        { title: zh ? "模型" : "Model", dataIndex: "model", render: (value: string) => <span className="font-mono text-xs">{value}</span> },
                        { title: zh ? "Token" : "Tokens", dataIndex: "spent", render: (value: number) => format(value) },
                        { title: zh ? "调用次数" : "Calls", dataIndex: "calls", width: 110, render: (value: number) => format(value) },
                    ]}
                />
            </div>
        </section>
    );
}
