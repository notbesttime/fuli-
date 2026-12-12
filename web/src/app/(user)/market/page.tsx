"use client";

import { ChevronDown, ChevronUp, LayoutGrid, Search, Table2 } from "lucide-react";
import { useDeferredValue, useEffect, useMemo, useState } from "react";
import type { CSSProperties, ComponentProps, ReactNode } from "react";
import { Alert, Descriptions, Empty, Input, Modal, Spin, Table, Tag, Typography } from "antd";
import type { MarketBillingMode, MarketFilters, MarketGroupPrice, MarketListing, MarketModel } from "@/constant/model-market";
import { buildMarketListings, buildMarketModels, filterMarketListings, formatMarketPrice, marketBillingModeLabels, marketBillingUnit, marketConstraintTags, marketEndpointLabels, marketFacetEnabled, marketPlatform } from "@/constant/model-market";
import { VendorIcon } from "@/components/vendor-icon";
import { useConfigStore } from "@/stores/use-config-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { doneNavigationProgress, startNavigationProgress } from "@/components/layout/navigation-progress";

const chipColors = ["#a52a2a", "#0f766e", "#1d4ed8", "#7e22ce", "#a16207", "#be185d", "#166534"];

function chipColor(value: string) {
    let hash = 0;
    for (const char of value) hash = (hash * 31 + char.charCodeAt(0)) >>> 0;
    return chipColors[hash % chipColors.length];
}

const smallTagStyle: CSSProperties = { fontSize: 10, lineHeight: "16px", padding: "0 6px", margin: 0 };

function SmallTag(props: ComponentProps<typeof Tag>) {
    return <Tag {...props} style={{ ...smallTagStyle, ...(props.style || {}) }} />;
}

function renderPrice(price: number, mode: MarketBillingMode) {
    if (price <= 0) return <Typography.Text type="secondary">未定价</Typography.Text>;
    return (
        <span className="whitespace-nowrap tabular-nums">
            <span className="font-medium">{formatMarketPrice(price)}</span>
            <span className="ml-1 text-xs text-[var(--ant-color-text-secondary)]">{marketBillingUnit(mode)}</span>
        </span>
    );
}

function renderPriceBreakdown(model: MarketModel, group: MarketGroupPrice, actual: boolean) {
    if (actual && !group.available) return <SmallTag>暂无渠道</SmallTag>;
    return (
        <div className="space-y-1">
            <div><span className="mr-1 text-xs text-[var(--ant-color-text-tertiary)]">通用</span>{renderPrice(actual ? group.price || 0 : model.basePrice, model.billingMode)}</div>
            {group.resolutions.map((resolution) => (
                <div key={resolution.resolution} className="whitespace-nowrap">
                    <span className="mr-1 text-xs text-[var(--ant-color-text-tertiary)]">{resolution.resolution.toUpperCase()}</span>
                    {renderPrice(actual ? resolution.price || 0 : resolution.basePrice, resolution.billingMode)}
                </div>
            ))}
        </div>
    );
}

type ChipOption = { value: string; label: string; count?: number; suffix?: string; accent?: string; icon?: ReactNode; disabled?: boolean };

function Chips({ value, options, onChange, stack = false }: { value: string; options: ChipOption[]; onChange: (value: string) => void; stack?: boolean }) {
    const dark = useThemeStore((state) => state.theme === "dark");
    return (
        <div className="flex flex-wrap items-center gap-1.5">
            {options.map((option) => {
                const active = option.value === value;
                const base = "inline-flex items-center rounded-md border px-2 py-0.5 text-xs leading-5 font-medium transition" + (stack ? " w-full justify-between gap-2" : "") + (option.disabled ? " cursor-not-allowed opacity-50" : "");
                const chipStyle: CSSProperties = active
                    ? { backgroundColor: dark ? "#f3f4f6" : "#111827", color: dark ? "#111827" : "#ffffff", borderColor: "transparent" }
                    : { backgroundColor: dark ? "#374151" : "#f3f4f6", color: dark ? "#f9fafb" : "#374151", borderColor: dark ? "#4b5563" : "#d1d5db" };
                return (
                    <button
                        key={option.value}
                        type="button"
                        aria-pressed={active}
                        disabled={option.disabled}
                        title={option.disabled ? "当前筛选条件下没有匹配结果" : option.label}
                        onClick={() => onChange(option.value)}
                        className={base}
                        style={chipStyle}
                    >
                        {option.icon ? <span className="mr-1 inline-flex items-center">{option.icon}</span> : null}
                        {option.accent ? <span className="mr-1 inline-block size-2 rounded-full" style={{ backgroundColor: option.accent }} /> : null}
                        <span className={stack ? "min-w-0 truncate" : undefined}>{option.label}</span>
                        {option.suffix ? <span className="ml-1 shrink-0 text-xs font-semibold opacity-85 tabular-nums">{option.suffix}</span> : null}
                        {typeof option.count === "number" ? <span className="ml-1 shrink-0 text-xs font-medium opacity-85 tabular-nums">{option.count}</span> : null}
                    </button>
                );
            })}
        </div>
    );
}

function FilterSection({ title, defaultOpen = true, children }: { title: string; defaultOpen?: boolean; children: ReactNode }) {
    const [open, setOpen] = useState(defaultOpen);
    const dark = useThemeStore((state) => state.theme === "dark");
    return (
        <section>
            <button
                type="button"
                aria-expanded={open}
                onClick={() => setOpen((value) => !value)}
                className="flex w-full items-center justify-between gap-2 px-1 py-2.5 text-sm font-semibold"
                style={{ color: dark ? "#f3f4f6" : "#111827" }}
            >
                <span>{title}</span>
                {open ? <ChevronUp className="size-4" style={{ color: dark ? "#9ca3af" : "#6b7280" }} /> : <ChevronDown className="size-4" style={{ color: dark ? "#9ca3af" : "#6b7280" }} />}
            </button>
            {open ? <div className="px-1 pb-3">{children}</div> : null}
        </section>
    );
}

function formatRatio(value: number) {
    return new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 4, useGrouping: false }).format(value);
}

type ViewMode = "table" | "card";

export default function MarketPage() {
    const publicSettings = useConfigStore((state) => state.publicSettings);
    const isLoading = useConfigStore((state) => state.isPublicSettingsLoading);
    const [keyword, setKeyword] = useState("");
    const [vendorFilter, setVendorFilter] = useState<string>("all");
    const [groupFilter, setGroupFilter] = useState<string>("all");
    const [billingFilter, setBillingFilter] = useState<MarketBillingMode | "all">("all");
    const [endpointFilter, setEndpointFilter] = useState<MarketModel["kind"] | "all">("all");
    const [viewMode, setViewMode] = useState<ViewMode>("card");
    const [detail, setDetail] = useState<MarketListing | null>(null);
    const [metrics, setMetrics] = useState<{ models: Record<string, { successRate: number; avgLatencyMs: number; avgThroughput: number; calls: number; idle: boolean }>; coolingChannels: string[] }>({ models: {}, coolingChannels: [] });
    useEffect(() => {
        let alive = true;
        const load = () => fetch("/api/market/metrics").then((res) => res.json()).then((payload) => {
            if (!alive) return;
            const data = payload?.data;
            if (data?.models) setMetrics({ models: data.models, coolingChannels: data.coolingChannels || [] });
        }).catch(() => undefined);
        void load();
        const timer = window.setInterval(load, 60000);
        return () => { alive = false; window.clearInterval(timer); };
    }, []);
    const dark = useThemeStore((state) => state.theme === "dark");
    useEffect(() => {
        if (isLoading) startNavigationProgress();
        else doneNavigationProgress();
    }, [isLoading]);
    const modelChannel = publicSettings?.modelChannel;
    const groups = modelChannel?.pricing?.groups?.length ? modelChannel.pricing.groups : [{ id: "default", name: "默认分组", ratio: 1, desc: "" }];
    const models = useMemo(() => buildMarketModels(modelChannel?.modelCosts, modelChannel?.pricing, [...(modelChannel?.availableModels || []), ...(modelChannel?.availableWorkflows || [])], modelChannel?.channels), [modelChannel]);
    const listings = useMemo(() => buildMarketListings(models), [models]);
    const deferredKeyword = useDeferredValue(keyword);
    const filters = useMemo<MarketFilters>(() => ({
        platform: vendorFilter,
        groupId: groupFilter,
        ratio: "all",
        billingMode: billingFilter,
        endpoint: endpointFilter,
        keyword: deferredKeyword,
    }), [vendorFilter, groupFilter, billingFilter, endpointFilter, deferredKeyword]);
    const flatListings = useMemo<MarketListing[]>(() => {
        return models.flatMap((model) => {
            const available = model.prices.filter((price) => price.available);
            const specific = available.filter((price) => price.id !== "default");
            const candidates = specific.length ? specific : available;
            if (!candidates.length) return [];
            const group = groupFilter === "all"
                ? [...candidates].sort((a, b) => a.ratio - b.ratio || a.name.localeCompare(b.name))[0]
                : candidates.find((price) => price.id === groupFilter);
            return group ? [{ model, group }] : [];
        });
    }, [models, groupFilter]);
    const filteredListings = useMemo(() => filterMarketListings(flatListings, { ...filters, groupId: "all" }), [flatListings, filters]);
    const visibleGroupIds = useMemo(() => new Set(listings.filter((entry) => entry.group.available).map((entry) => entry.group.id)), [listings]);
    // 分组顺序沿用后台「模型与价格」中配置的顺序（DeepSeek 类 / GPT 类 / 其他相邻），不再按倍率重排。
    const visibleGroups = groups.filter((group) => group.id !== "default" && visibleGroupIds.has(group.id));
    const vendors = [...new Set(listings.map(({ model }) => marketPlatform(model)))].sort((a, b) => a.localeCompare(b));
    const endpoints = [...new Set(models.map((model) => model.kind))];
    const billingModes: MarketBillingMode[] = ["image", "second", "request", "token"];
    const visibleModelCount = new Set(filteredListings.map(({ model }) => model.model)).size;
    const totalModelCount = models.length;
    const filtering = vendorFilter !== "all" || groupFilter !== "all" || billingFilter !== "all" || endpointFilter !== "all" || deferredKeyword.trim() !== "";

    const vendorCounts = useMemo(() => {
        const byVendor: Record<string, Set<string>> = {};
        for (const { model } of listings) {
            const key = marketPlatform(model);
            if (!byVendor[key]) byVendor[key] = new Set();
            byVendor[key].add(model.model);
        }
        const result: Record<string, number> = {};
        for (const key of Object.keys(byVendor)) result[key] = byVendor[key].size;
        return result;
    }, [listings]);
    const endpointCounts = useMemo(() => {
        const result: Record<string, number> = {};
        for (const model of models) result[model.kind] = (result[model.kind] || 0) + 1;
        return result;
    }, [models]);
    const billingCounts = useMemo(() => {
        const result: Record<string, number> = {};
        for (const model of models) result[model.billingMode] = (result[model.billingMode] || 0) + 1;
        return result;
    }, [models]);

    const filterSections = (
        <>
            <FilterSection title="分组">
                <Chips
                    value={groupFilter}
                    onChange={setGroupFilter}
                    stack
                    options={[
                        { value: "all", label: "所有分组" },
                        ...visibleGroups.map((group) => ({ value: group.id, label: group.name, suffix: "×" + formatRatio(group.ratio), disabled: !marketFacetEnabled(listings, filters, "groupId", group.id) })),
                    ]}
                />
            </FilterSection>
            <FilterSection title="所有供应商">
                <Chips
                    value={vendorFilter}
                    onChange={setVendorFilter}
                    options={[
                        { value: "all", label: "所有供应商", count: totalModelCount },
                        ...vendors.map((vendor) => ({ value: vendor, label: vendor, icon: <VendorIcon vendor={vendor} size={12} />, count: vendorCounts[vendor] || 0, disabled: !marketFacetEnabled(listings, filters, "platform", vendor) })),
                    ]}
                />
            </FilterSection>
            <FilterSection title="计费">
                <Chips
                    value={billingFilter}
                    onChange={(value) => setBillingFilter(value as MarketBillingMode | "all")}
                    options={[
                        { value: "all", label: "全部", count: totalModelCount },
                        ...billingModes.map((mode) => ({ value: mode, label: marketBillingModeLabels[mode], count: billingCounts[mode] || 0, disabled: !marketFacetEnabled(listings, filters, "billingMode", mode) })),
                    ]}
                />
            </FilterSection>
            <FilterSection title="端点">
                <Chips
                    value={endpointFilter}
                    onChange={(value) => setEndpointFilter(value as MarketModel["kind"] | "all")}
                    options={[
                        { value: "all", label: "全部", count: totalModelCount },
                        ...endpoints.map((kind) => ({ value: kind, label: marketEndpointLabels[kind], count: endpointCounts[kind] || 0, disabled: !marketFacetEnabled(listings, filters, "endpoint", kind) })),
                    ]}
                />
            </FilterSection>
        </>
    );

    const modelBrand = (entry: MarketListing) => {
        const vendor = marketPlatform(entry.model);
        if (vendor && !/硅基流动|siliconflow/i.test(vendor)) return vendor;
        const name = entry.model.model;
        if (/deepseek/i.test(name)) return "DeepSeek";
        if (/qwen|通义/i.test(name)) return "Qwen";
        if (/glm|zai-org|zhipu/i.test(name)) return "GLM";
        if (/ling|inclusionai/i.test(name)) return "Ling";
        if (/seed|bytedance/i.test(name)) return "Seed";
        return vendor;
    };

    const modelStatus = (entry: MarketListing) => {
        const metric = metrics.models[entry.model.model];
        const channels = entry.group.channels || [];
        const allCooling = channels.length > 0 && channels.every((channel) => metrics.coolingChannels.includes(channel.id));
        if (metric && !metric.idle && metric.calls > 0) {
            return { successRate: metric.successRate, latency: metric.avgLatencyMs as number | undefined, throughput: metric.avgThroughput as number | undefined };
        }
        // 窗口内无调用：不伪造 100%，显示“未测试”；仅全部渠道冷却时显式 0%
        return { successRate: allCooling ? 0 : undefined, latency: undefined as number | undefined, throughput: undefined as number | undefined };
    };

    const renderCard = (entry: MarketListing) => (
        <div key={entry.group.id + ":" + entry.model.model} onClick={() => setDetail(entry)} className="group flex cursor-pointer flex-col gap-3 rounded-2xl border border-[var(--ant-color-border-secondary)] bg-[var(--ant-color-bg-container)] p-4 transition hover:border-[var(--ant-color-primary-border)] hover:shadow-sm">
            <div className="flex items-start gap-2">
                <VendorIcon vendor={modelBrand(entry)} size={20} />
                <div className="min-w-0 flex-1">
                    <div className="break-all font-mono text-[13px] font-semibold leading-5">{entry.model.model}</div>
                    <div className="text-[11px] text-[var(--ant-color-text-tertiary)]">{modelBrand(entry)}</div>
                </div>
            </div>
            <div className="flex flex-wrap items-center gap-1">
                <SmallTag><VendorIcon vendor={modelBrand(entry)} />{modelBrand(entry)}</SmallTag>
                <SmallTag>{marketEndpointLabels[entry.model.kind]}</SmallTag>
                {(entry.model.tiers?.length || 0) > 0 ? <SmallTag className="!text-amber-600 dark:!text-amber-400">动态计费 · {entry.model.tiers!.length}档</SmallTag> : null}
                {entry.model.timePricing?.enabled ? <SmallTag className="!text-rose-600 dark:!text-rose-400">峰谷定价</SmallTag> : null}
                {marketConstraintTags(entry.model).map((tag) => (
                    <SmallTag key={tag} className="!text-amber-600 dark:!text-amber-400">{tag}</SmallTag>
                ))}
                {entry.model.tags.filter((tag) => !["text", "image"].includes(tag)).slice(0, 2).map((tag) => (
                    <SmallTag key={tag} className="!text-[var(--ant-color-primary)]">{tag}</SmallTag>
                ))}
            </div>
            <p className="m-0 line-clamp-2 min-h-[32px] text-xs leading-4 text-[var(--ant-color-text-tertiary)]">{entry.model.desc || "暂无描述。"}</p>
            <div className="text-[12px] font-medium text-[var(--ant-color-primary)]">{billingLabel(entry.model.billingMode)}</div>
            {entry.model.billingMode === "token" ? (
                <div className={`grid gap-2 ${(entry.model.cacheWritePrice || 0) > 0 ? "grid-cols-2" : "grid-cols-3"}`}>
                    {[
                        { label: "输入", display: (entry.model.officialInputPrice || entry.model.inputPrice) * (entry.group?.ratio || 1), standard: entry.model.inputPrice },
                        { label: "输出", display: (entry.model.officialOutputPrice || entry.model.outputPrice) * (entry.group?.ratio || 1), standard: entry.model.outputPrice },
                        { label: "缓存读", display: (entry.model.officialCachePrice || entry.model.cachePrice) * (entry.group?.ratio || 1), standard: entry.model.cachePrice },
                        ...((entry.model.cacheWritePrice || 0) > 0 ? [{ label: "缓存写", display: (entry.model.officialCacheWritePrice || entry.model.cacheWritePrice) * (entry.group?.ratio || 1), standard: entry.model.cacheWritePrice }] : []),
                    ].map((item) => (
                        <div key={item.label}>
                            <div className="text-[11px] text-[var(--ant-color-text-tertiary)]">{item.label}</div>
                            <div className="text-[15px] font-semibold leading-6">¥{formatMarketPrice(item.display || 0)}</div>
                            <div className="text-[10px] text-[var(--ant-color-text-tertiary)]">标准 ¥{formatMarketPrice(item.standard || 0)} / 1M</div>
                        </div>
                    ))}
                </div>
            ) : (
                <div>
                    <div className="text-[11px] text-[var(--ant-color-text-tertiary)]">单价</div>
                    <div className="text-[15px] font-semibold leading-6">¥{formatMarketPrice(entry.group.price || 0)} <span className="text-[10px] font-normal text-[var(--ant-color-text-tertiary)]">{marketBillingUnit(entry.model.billingMode)}</span></div>
                </div>
            )}
            <div className="space-y-1 border-t border-dashed border-[var(--ant-color-border-secondary)] pt-2 text-xs">
                <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-[var(--ant-color-text-tertiary)]" title={entry.group.name}>{entry.group.name}</span>
                    <span className="shrink-0 font-medium tabular-nums text-[var(--ant-color-text-secondary)]">×{formatRatio(entry.group.ratio)}</span>
                </div>
                <div className="flex items-center justify-between gap-2">
                    <span className="text-[var(--ant-color-text-tertiary)]">分组</span>
                    <span className="truncate text-[var(--ant-color-text-secondary)]" title={availableGroupNames(entry.model)}>{availableGroupNames(entry.model)}</span>
                </div>
                <div className="flex items-center justify-between gap-2">
                    <span className="text-[var(--ant-color-text-tertiary)]">端点</span>
                    <span className="truncate text-[var(--ant-color-text-secondary)]">{marketEndpointLabels[entry.model.kind]}{entry.model.tags.filter((tag) => !["text", "image"].includes(tag)).slice(0, 2).map((tag) => " · " + tag).join("")}</span>
                </div>
            </div>
            <div className="flex items-center justify-between gap-2 border-t border-[var(--ant-color-border-secondary)] pt-2">
                <div className="flex items-center gap-3 text-[11px]">
                    <span className="text-[var(--ant-color-text-tertiary)]">状态</span>
                    <span className={"font-semibold " + statusClass(modelStatus(entry).successRate)}>{formatStatus(modelStatus(entry).successRate)}</span>
                    <span className="text-[var(--ant-color-text-tertiary)]">延迟</span>
                    <span className="font-medium">{formatLatency(modelStatus(entry).latency)}</span>
                    <span className="text-[var(--ant-color-text-tertiary)]">吞吐</span>
                    <span className="font-medium">{formatThroughput(modelStatus(entry).throughput)}</span>
                </div>
                <span className="shrink-0 text-[11px] text-[var(--ant-color-primary)]">详情 ›</span>
            </div>
        </div>
    );

    const renderTable = (entries: MarketListing[]) => (
        <Table<MarketListing>
            rowKey={(entry) => entry.group.id + ":" + entry.model.model}
            size="middle"
            scroll={{ x: 1160 }}
            pagination={false}
            dataSource={entries}
            columns={[
                {
                    title: "模型",
                    width: 245,
                    render: (_, entry) => (
                        <div className="min-w-0">
                            <div className="break-all font-mono text-sm font-medium">{entry.model.model}</div>
                            {entry.model.desc ? <div className="mt-0.5 line-clamp-1 text-xs text-[var(--ant-color-text-tertiary)]" title={entry.model.desc}>{entry.model.desc}</div> : null}
                            <SmallTag className="mt-1"><VendorIcon vendor={marketPlatform(entry.model)} />{marketPlatform(entry.model)}</SmallTag>
                            <div className="mt-1 flex flex-wrap gap-1">
                                {marketConstraintTags(entry.model).map((tag) => (
                                    <SmallTag key={tag} className="!text-amber-600 dark:!text-amber-400">{tag}</SmallTag>
                                ))}
                            </div>
                        </div>
                    ),
                },
                { title: "计费", width: 90, render: (_, entry) => <SmallTag>{marketBillingModeLabels[entry.model.billingMode]}</SmallTag> },
                { title: "基础价", width: 185, render: (_, entry) => renderPriceBreakdown(entry.model, entry.group, false) },
                { title: "本组价格", width: 195, render: (_, entry) => renderPriceBreakdown(entry.model, entry.group, true) },
                {
                    title: "标签",
                    width: 180,
                    render: (_, entry) => entry.model.tags.length ? <div className="flex flex-wrap gap-1">{entry.model.tags.map((tag) => <SmallTag key={tag}>{tag}</SmallTag>)}</div> : <Typography.Text type="secondary">—</Typography.Text>,
                },
            ]}
        />
    );

    return (
        <main className="h-full w-full overflow-y-auto">
            <div className="w-full px-4 py-6 sm:px-6">
                <header className="mb-4">
                    <Typography.Title level={3} className="!mb-1">模型广场</Typography.Title>
                    <Typography.Text type="secondary">查看各调用组可用模型与人民币价格；组内价格会按倍率计算。</Typography.Text>
                </header>

                <div className="mb-4 flex flex-wrap items-center gap-3 rounded-lg border border-[var(--ant-color-border-secondary)] bg-[var(--ant-color-bg-container)] px-4 py-2.5">
                    <span className="text-sm font-semibold">
                        {visibleModelCount} 个模型
                        {filtering && totalModelCount !== visibleModelCount ? <span className="ml-1 text-[13px] font-normal text-[var(--ant-color-text-tertiary)]">/ 共 {totalModelCount} 个</span> : null}
                    </span>
                    <Input
                        aria-label="搜索模型"
                        allowClear
                        prefix={<Search className="size-4 opacity-60" />}
                        placeholder="搜索模型、厂商或标签"
                        value={keyword}
                        onChange={(event) => setKeyword(event.target.value)}
                        className="w-full max-w-xs"
                    />
                    <div className="ml-auto flex items-center gap-1">
                        <button
                            type="button"
                            aria-label="表格视图"
                            aria-pressed={viewMode === "table"}
                            onClick={() => setViewMode("table")}
                            className={"flex size-8 items-center justify-center rounded-md border transition " + (viewMode === "table" ? "border-[var(--ant-color-primary)] bg-[var(--ant-color-primary)] text-[var(--ant-color-text-light-solid)]" : "border-[var(--ant-color-border)] text-[var(--ant-color-text-secondary)] hover:brightness-95")}
                        >
                            <Table2 className="size-4" />
                        </button>
                        <button
                            type="button"
                            aria-label="卡片视图"
                            aria-pressed={viewMode === "card"}
                            onClick={() => setViewMode("card")}
                            className={"flex size-8 items-center justify-center rounded-md border transition " + (viewMode === "card" ? "border-[var(--ant-color-primary)] bg-[var(--ant-color-primary)] text-[var(--ant-color-text-light-solid)]" : "border-[var(--ant-color-border)] text-[var(--ant-color-text-secondary)] hover:brightness-95")}
                        >
                            <LayoutGrid className="size-4" />
                        </button>
                    </div>
                </div>

                <div className="mb-4 lg:hidden">
                    <details className="overflow-hidden rounded-lg border border-[var(--ant-color-border-secondary)] bg-[var(--ant-color-bg-container)]">
                        <summary className="flex cursor-pointer list-none items-center justify-between gap-3 px-4 py-3 text-sm font-medium [&::-webkit-details-marker]:hidden">
                            <span>筛选</span>
                            <span className="whitespace-nowrap text-[13px] font-medium text-[var(--ant-color-text-secondary)]">{visibleModelCount} 个模型 · {visibleGroups.length} 个分组</span>
                        </summary>
                        <div className="divide-y divide-gray-200 border-t border-gray-200 px-3 py-1 dark:divide-gray-700 dark:border-gray-700">{filterSections}</div>
                    </details>
                </div>

                <div className="flex items-start gap-5">
                    <aside className="sticky top-4 hidden w-72 shrink-0 lg:block">
                        <div className="divide-y divide-gray-200 rounded-lg border px-3 py-1 dark:divide-gray-700" style={{ backgroundColor: dark ? "#111827" : "#ffffff", borderColor: dark ? "#374151" : "#e5e7eb" }}>
                            {filterSections}
                        </div>
                    </aside>
                    <section className="min-w-0 flex-1">
                        {groupFilter === "welfare-image" ? (() => {
                            const group = groups.find((item) => item.id === "welfare-image");
                            const remaining = group?.sharedQuota ? Math.max(0, group.sharedQuota - (group.sharedUsed || 0)) : null;
                            return <div className="mb-4"><Alert type="info" showIcon title="📢 福利GPT生图规则" description={<>累计消费满 <b>0.06 算力点</b> 解锁；全平台共享 <b>100 次</b>；本组每次固定扣 <b>0.009 算力点</b>，不按模型原价。{remaining !== null ? <>当前剩余 <b>{remaining}/100</b> 次。</> : null}</>} /></div>;
                        })() : groupFilter === "welfare-deepseek" ? (
                            <div className="mb-4"><Alert type="info" showIcon title="📢 福利deepseek[自部署] 规则" description={<>累计消费满 <b>0.1 算力点</b> 解锁；本组按官网价 <b>×0.02</b> 计费，不按模型原价；实测速度约 <b>95 tok/s</b>，高峰期可用率 <b>70–85%</b>；测试分组，请求失败会自动切换到你设置的备选分组。</>} /></div>
                        ) : null}
                        <Spin spinning={isLoading}>
                            {filteredListings.length === 0 ? (
                                <Empty description={listings.length ? "没有符合条件的模型" : "暂无模型，请稍后查看"} />
                            ) : viewMode === "table" ? (
                                renderTable(filteredListings)
                            ) : (
                                <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">{filteredListings.map((entry) => renderCard(entry))}</div>
                            )}
                        </Spin>
                    </section>
                </div>
            </div>
            <Modal
                open={Boolean(detail)}
                onCancel={() => setDetail(null)}
                footer={null}
                width={640}
                title={detail ? detail.model.model : ""}
            >
                {detail ? (
                    <div className="space-y-4">
                        <div className="flex flex-wrap items-center gap-1">
                            <SmallTag><VendorIcon vendor={marketPlatform(detail.model)} />{marketPlatform(detail.model)}</SmallTag>
                            <SmallTag>{marketBillingModeLabels[detail.model.billingMode]}</SmallTag>
                            <SmallTag>{marketEndpointLabels[detail.model.kind]}</SmallTag>
                            {detail.model.tags.map((tag) => <SmallTag key={tag}>{tag}</SmallTag>)}
                        </div>
                        {detail.model.desc ? <p className="m-0 whitespace-pre-wrap text-sm leading-6 text-[var(--ant-color-text-secondary)]">{detail.model.desc}</p> : null}
                        <Descriptions column={1} size="small" bordered>
                            {detail.model.billingMode === "token" ? (
                                <>
                                    <Descriptions.Item label="官方定价（标准价）">
                                        输入 {formatMarketPrice(detail.model.inputPrice || 0)} · 输出 {formatMarketPrice(detail.model.outputPrice || 0)} · 缓存读 {formatMarketPrice(detail.model.cachePrice || 0)} · 缓存写 {formatMarketPrice(detail.model.cacheWritePrice || 0)} <span className="text-[11px] opacity-60">元/百万 tokens</span>
                                    </Descriptions.Item>
                                    <Descriptions.Item label={`本分组定价（×${formatRatio(detail.group.ratio)}）`}>
                                        输入 {formatMarketPrice((detail.model.officialInputPrice || detail.model.inputPrice || 0) * detail.group.ratio)} · 输出 {formatMarketPrice((detail.model.officialOutputPrice || detail.model.outputPrice || 0) * detail.group.ratio)} · 缓存读 {formatMarketPrice((detail.model.officialCachePrice || detail.model.cachePrice || 0) * detail.group.ratio)} · 缓存写 {formatMarketPrice((detail.model.officialCacheWritePrice || detail.model.cacheWritePrice || 0) * detail.group.ratio)} <span className="text-[11px] opacity-60">元/百万 tokens</span>
                                    </Descriptions.Item>
                                </>
                            ) : (
                                <Descriptions.Item label="单价">{formatMarketPrice(detail.model.basePrice)} {marketBillingUnit(detail.model.billingMode)}</Descriptions.Item>
                            )}
                                                    </Descriptions>
                        {detail.model.billingMode === "token" && (detail.model.tiers?.length || 0) > 0 ? (
                            <div className="space-y-2">
                                <div className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                                    <span className="rounded-md bg-amber-500/15 px-1.5 py-0.5 text-[11px] font-medium text-amber-600 dark:text-amber-400">动态计费</span>
                                    <span className="text-xs font-normal text-[var(--ant-color-text-tertiary)]">价格根据用量档位和请求条件动态调整</span>
                                </div>
                                <div className="overflow-x-auto rounded-xl border" style={{ borderColor: "var(--ant-color-border)" }}>
                                    <table className="w-full min-w-[520px] border-collapse text-xs">
                                        <thead>
                                            <tr className="text-left text-[var(--ant-color-text-tertiary)]">
                                                <th className="px-3 py-2 font-medium">档位</th>
                                                <th className="px-3 py-2 font-medium">说明</th>
                                                <th className="px-3 py-2 font-medium">输入</th>
                                                <th className="px-3 py-2 font-medium">输出</th>
                                                <th className="px-3 py-2 font-medium">缓存读取</th>
                                                <th className="px-3 py-2 font-medium">缓存写入</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {detail.model.tiers!.map((tier) => (
                                                <tr key={tier.key} className="border-t" style={{ borderColor: "var(--ant-color-border)" }}>
                                                    <td className="px-3 py-2"><span className="rounded bg-[var(--ant-color-primary-bg)] px-2 py-0.5 text-[11px] text-[var(--ant-color-primary)]">{tier.key}</span></td>
                                                    <td className="px-3 py-2 text-[var(--ant-color-text-secondary)]">{tier.description || (tier.maxInputTokens ? `完整输入长度 ≤ ${tier.maxInputTokens} tokens` : "不限")}</td>
                                                    <td className="px-3 py-2">¥{formatMarketPrice(tier.inputPrice * detail.group.ratio)}</td>
                                                    <td className="px-3 py-2">¥{formatMarketPrice(tier.outputPrice * detail.group.ratio)}</td>
                                                    <td className="px-3 py-2">¥{formatMarketPrice(tier.cachePrice * detail.group.ratio)}</td>
                                                    <td className="px-3 py-2">¥{formatMarketPrice(tier.cacheWritePrice * detail.group.ratio)}</td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                                <div className="text-[11px] leading-4 text-[var(--ant-color-text-tertiary)]">档位价格为官网基准价；实际扣费 = 命中档位价 × 所选调用分组倍率。</div>
                            </div>
                        ) : null}
                        {detail.model.billingMode === "token" && detail.model.timePricing?.enabled ? (
                            <div className="space-y-2">
                                <div className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                                    <span className="rounded-md bg-rose-500/15 px-1.5 py-0.5 text-[11px] font-medium text-rose-600 dark:text-rose-400">峰谷定价</span>
                                    <span className="text-xs font-normal text-[var(--ant-color-text-tertiary)]">{timePricingWindowLabel(detail.model.timePricing)}</span>
                                </div>
                                <div className="overflow-x-auto rounded-xl border" style={{ borderColor: "var(--ant-color-border)" }}>
                                    <table className="w-full min-w-[520px] border-collapse text-xs">
                                        <thead>
                                            <tr className="text-left text-[var(--ant-color-text-tertiary)]">
                                                <th className="px-3 py-2 font-medium">时段</th>
                                                <th className="px-3 py-2 font-medium">输入</th>
                                                <th className="px-3 py-2 font-medium">输出</th>
                                                <th className="px-3 py-2 font-medium">缓存读取</th>
                                                <th className="px-3 py-2 font-medium">缓存写入</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {(["peak", "offPeak"] as const).map((key) => {
                                                const set = detail.model.timePricing?.[key] || {};
                                                const label = key === "peak" ? "高峰" : "空闲";
                                                return (
                                                    <tr key={key} className="border-t" style={{ borderColor: "var(--ant-color-border)" }}>
                                                        <td className="px-3 py-2"><span className={`rounded px-2 py-0.5 text-[11px] ${key === "peak" ? "bg-rose-500/15 text-rose-600 dark:text-rose-400" : "bg-[var(--ant-color-primary-bg)] text-[var(--ant-color-primary)]"}`}>{label}</span></td>
                                                        <td className="px-3 py-2">¥{formatMarketPrice((set.input || detail.model.inputPrice || 0) * detail.group.ratio)}</td>
                                                        <td className="px-3 py-2">¥{formatMarketPrice((set.output || detail.model.outputPrice || 0) * detail.group.ratio)}</td>
                                                        <td className="px-3 py-2">¥{formatMarketPrice((set.cache || detail.model.cachePrice || 0) * detail.group.ratio)}</td>
                                                        <td className="px-3 py-2">¥{formatMarketPrice((set.cacheWrite || detail.model.cacheWritePrice || 0) * detail.group.ratio)}</td>
                                                    </tr>
                                                );
                                            })}
                                        </tbody>
                                    </table>
                                </div>
                                <div className="text-[11px] leading-4 text-[var(--ant-color-text-tertiary)]">高峰价 / 空闲价为官网基准价；实际扣费 = 当前时段价格 × 所选调用分组倍率。</div>
                            </div>
                        ) : null}

                    </div>
                ) : null}
            </Modal>
        </main>
    );
}

function timePricingWindowLabel(timePricing: MarketModel["timePricing"]) {
    if (!timePricing?.enabled) return "";
    const weekdayNames = ["周一", "周二", "周三", "周四", "周五", "周六", "周日"];
    const days = (timePricing.weekdays?.length || 0) === 0 ? "每天" : timePricing.weekdays!.map((day) => weekdayNames[day - 1] || "").filter(Boolean).join("、");
    const windows = (timePricing.peakWindows?.length || 0) === 0 ? "无高峰时段" : timePricing.peakWindows!.map((window) => `${window.start}–${window.end}`).join("、");
    return `${days} ${windows} 为高峰，其余时间为空闲`;
}

function statusClass(rate?: number) {
    if (rate === undefined) return "text-[var(--ant-color-text-tertiary)]";
    if (rate >= 0.99) return "text-emerald-600 dark:text-emerald-400";
    if (rate >= 0.9) return "text-amber-600 dark:text-amber-400";
    return "text-rose-600 dark:text-rose-400";
}

function formatStatus(rate?: number) {
    if (rate === undefined) return "未测试";
    const percent = Math.max(0, Math.min(1, rate)) * 100;
    return percent >= 99.5 ? "100%" : percent.toFixed(1) + "%";
}

function formatLatency(ms?: number) {
    if (ms === undefined || !Number.isFinite(ms) || ms <= 0) return "—";
    return ms >= 1000 ? (ms / 1000).toFixed(1) + "s" : Math.round(ms) + "ms";
}

function formatThroughput(tps?: number) {
    if (tps === undefined || !Number.isFinite(tps) || tps <= 0) return "—";
    return tps.toFixed(1) + " tok/s";
}

function billingLabel(mode: MarketBillingMode) {
    if (mode === "token") return "按量计费";
    if (mode === "second") return "按秒计费";
    if (mode === "request") return "按次计费";
    return "按张计费";
}

// 默认分组只作为兜底路由，不在模型广场展示；只有完全没有具体分组时才回退。
function availableGroupNames(model: MarketModel) {
    const specific = model.prices.filter((price) => price.available && price.id !== "default");
    const list = specific.length ? specific : model.prices.filter((price) => price.available);
    return list.map((price) => price.name).join("、");
}
