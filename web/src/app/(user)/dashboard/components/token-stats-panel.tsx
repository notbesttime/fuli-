"use client";

import { useEffect, useMemo, useState } from "react";
import { DatePicker, Segmented, Skeleton } from "antd";
import dayjs, { type Dayjs } from "dayjs";

import { useAnimatedNumber } from "@/hooks/use-animated-number";
import { fetchTokenUsage, type TokenUsage, type TokenUsageRange } from "@/services/api/token-usage";
import { useConsolePreferences } from "@/stores/use-console-preferences";
import { useUserStore } from "@/stores/use-user-store";

const RANGE_OPTIONS: Array<{ label: string; value: TokenUsageRange }> = [
    { label: "今日", value: "today" },
    { label: "24h", value: "24h" },
    { label: "7 天", value: "7d" },
    { label: "30 天", value: "30d" },
    { label: "自定义", value: "custom" },
];

const formatNumber = (value: number) => value.toLocaleString("zh-CN", { maximumFractionDigits: 0 });
const formatFloat = (value: number) => value.toLocaleString("zh-CN", { maximumFractionDigits: 2 });

function RollingTotal({ value }: { value: number }) {
    const animated = useAnimatedNumber(value);
    return <span>{formatNumber(animated)}</span>;
}

type ControlledProps = {
    range?: TokenUsageRange;
    onRangeChange?: (range: TokenUsageRange) => void;
    dates?: [dayjs.Dayjs, dayjs.Dayjs] | null;
    onDatesChange?: (dates: [dayjs.Dayjs, dayjs.Dayjs] | null) => void;
    data?: TokenUsage | null;
    loading?: boolean;
};

export function TokenStatsPanel({ compact = false, creditsSpent, range: controlledRange, onRangeChange, dates: controlledDates, onDatesChange, data: controlledData, loading: controlledLoading }: { compact?: boolean; creditsSpent?: number } & ControlledProps) {
    const locale = useConsolePreferences((state) => state.locale);
    const token = useUserStore((state) => state.token);
    const [innerRange, setInnerRange] = useState<TokenUsageRange>("today");
    const [innerDates, setInnerDates] = useState<[Dayjs, Dayjs] | null>(null);
    const [innerData, setInnerData] = useState<TokenUsage | null>(null);
    const [innerLoading, setInnerLoading] = useState(false);
    const controlled = controlledRange !== undefined;
    const range = controlledRange ?? innerRange;
    const dates = controlledDates ?? innerDates;
    const data = controlledData !== undefined ? controlledData : innerData;
    const loading = controlledLoading ?? innerLoading;
    const setRange = (value: TokenUsageRange) => { if (onRangeChange) onRangeChange(value); setInnerRange(value); };
    const setDates = (value: [Dayjs, Dayjs] | null) => { if (onDatesChange) onDatesChange(value); setInnerDates(value); };

    useEffect(() => {
        if (controlled || !token) return;
        let alive = true;
        setInnerLoading(true);
        fetchTokenUsage(token, range, dates?.[0].format("YYYY-MM-DD"), dates?.[1].format("YYYY-MM-DD"))
            .then((result) => { if (alive) setInnerData(result); })
            .catch(() => { if (alive) setInnerData(null); })
            .finally(() => { if (alive) setInnerLoading(false); });
        return () => { alive = false; };
    }, [token, range, dates]);

    const cards = useMemo(() => {
        const total = data?.totalTokens || 0;
        return [
            { label: "总数", value: formatNumber(data?.calls || 0), hint: "统计计数", icon: "Σ" },
            { label: "总额度", value: "¥" + formatFloat(creditsSpent || 0), hint: "统计额度", icon: "¥" },
            {
                label: "总 Token 数",
                value: formatNumber(total),
                hint: `输入 ${formatNumber(data?.inputTokens || 0)} · 输出 ${formatNumber(data?.outputTokens || 0)} · 缓存 ${formatNumber(data?.cacheTokens || 0)}`,
                icon: "T",
            },
            { label: "平均 RPM", value: formatFloat(data?.avgRpm || 0), hint: "每分钟请求数", icon: "R" },
            { label: "平均 TPM", value: formatFloat(data?.avgTpm || 0), hint: "每分钟 Token 数", icon: "P" },
        ];
    }, [data, creditsSpent]);

    const selector = (
        <div className="flex flex-wrap items-center gap-2">
            <Segmented
                size="small"
                value={range}
                onChange={(value) => setRange(value as TokenUsageRange)}
                options={compact ? RANGE_OPTIONS.filter((option) => option.value !== "custom") : RANGE_OPTIONS}
            />
            {range === "custom" ? (
                <DatePicker.RangePicker
                    size="small"
                    allowClear
                    value={dates}
                    onChange={(value) => setDates(value && value[0] && value[1] ? [value[0], value[1]] : null)}
                />
            ) : null}
        </div>
    );

    if (compact) {
        return (
            <div className="rounded-xl border bg-background/60 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="text-sm font-medium">总 Token 消耗</div>
                    {selector}
                </div>
                {loading && !data ? <Skeleton active paragraph={false} className="mt-3" /> : (
                    <>
                        <div className="mt-3 text-2xl font-semibold tabular-nums"><RollingTotal value={data?.totalTokens || 0} /></div>
                        <div className="mt-1 text-xs text-muted-foreground">
                            输入 {formatNumber(data?.inputTokens || 0)} · 输出 {formatNumber(data?.outputTokens || 0)} · 缓存 {formatNumber(data?.cacheTokens || 0)}
                        </div>
                    </>
                )}
            </div>
        );
    }

    return (
        <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="text-sm font-semibold">用量统计</div>
                {selector}
            </div>
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
                {cards.map((card) => (
                    <div key={card.label} className="rounded-xl border bg-card p-4">
                        <div className="flex items-center gap-2 text-xs text-muted-foreground">
                            <span className="flex size-6 items-center justify-center rounded-md bg-primary/10 text-[11px] font-bold text-primary">{card.icon}</span>
                            {card.label}
                        </div>
                        {loading && !data ? <Skeleton active paragraph={false} className="mt-2" /> : (
                            <div className="mt-2 text-2xl font-semibold tabular-nums"><RollingTotal value={Number(String(card.value).replace(/[^0-9.]/g, "")) || 0} /></div>
                        )}
                        <div className="mt-1 text-xs text-muted-foreground">{card.hint}</div>
                    </div>
                ))}
            </div>
        </div>
    );
}
