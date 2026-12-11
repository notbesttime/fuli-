"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { notFound, useParams } from "next/navigation";
import { Activity, ArrowDown, ArrowUpRight, BarChart3, Bot, Copy, Globe, KeyRound, Pencil, Plus, RefreshCw, ScrollText, Settings2, ShieldCheck, Sparkles, Trash2, UserRound, Wallet } from "lucide-react";
import { Alert, App, Button, Collapse, DatePicker, Empty, Input, InputNumber, Modal, Popconfirm, Select, Skeleton, Switch, Table, Tag, Tooltip, type TableColumnsType } from "antd";
import dayjs, { type Dayjs } from "dayjs";
import { SummaryCards } from "../components/summary-cards";
import { doneNavigationProgress, startNavigationProgress } from "@/components/layout/navigation-progress";
import { AnalyticsCharts } from "../components/analytics-charts";
import { AnnouncementsPanel } from "../components/announcements-panel";
import { RechargePanel } from "@/components/recharge/recharge-modal";
import { BillingPreferences } from "@/components/profile/billing-preferences";
import { PackagePlans } from "@/components/profile/package-plans";
import { ProfileSummary } from "@/components/profile/profile-summary";

import { CreditSymbol } from "@/constant/credits";
import { useCopyText } from "@/hooks/use-copy-text";
import { consoleText } from "@/lib/console-locale";
import { fetchCreditOverview, type CreditLog, type CreditOverview } from "@/services/api/credits";
import { bulkDeleteApiKeys, createApiKey, fetchApiKeys, revokeApiKey, updateApiKey, type ApiKeySummary } from "@/services/api/api-keys";
import { useConsolePreferences } from "@/stores/use-console-preferences";
import { useUserStore } from "@/stores/use-user-store";
import { useConfigStore } from "@/stores/use-config-store";
import { cn } from "@/lib/utils";

const formatCredits = (value: number) => value.toLocaleString("zh-CN", { maximumFractionDigits: 6 });
const logTitle = (log: CreditLog) => log.remark || ({ redeem: "充值兑换", admin_adjust: "后台调整", ai_consume: "模型调用", ai_refund: "调用返还" } as Record<string, string>)[log.type] || log.type;
const modelFromExtra = (extra: string) => {
    try { return (JSON.parse(extra) as { model?: string }).model || ""; }
    catch { return ""; }
};

type SectionId = "overview" | "analytics" | "api-keys" | "usage-logs" | "audit-logs" | "credits" | "profile";


export default function DashboardPage() {
    const locale = useConsolePreferences((state) => state.locale);
    const accessToken = useUserStore((state) => state.token);
    const user = useUserStore((state) => state.user);
    const pricingGroups = useConfigStore((state) => state.publicSettings?.modelChannel.pricing.groups);
    const availableModels = useConfigStore((state) => state.publicSettings?.modelChannel.availableModels) || [];
    const selectedGroup = user?.preferredGroup || "default";
    const copyText = useCopyText();
    const [data, setData] = useState<CreditOverview | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState("");
    const { section } = useParams<{ section: string }>();
    const active = section as SectionId;
    const { message } = App.useApp();
    const [keys, setKeys] = useState<ApiKeySummary[]>([]);
    const [keysLoading, setKeysLoading] = useState(false);
    const [keysError, setKeysError] = useState("");
    const [keyCreating, setKeyCreating] = useState(false);
    const [revokingId, setRevokingId] = useState("");
    const [keyModalOpen, setKeyModalOpen] = useState(false);
    const [keyName, setKeyName] = useState("");
    const [keyGroups, setKeyGroups] = useState<string[]>([]); // 有序调用组：主力 + 兜底，最多 5 个
    const [keyProvider, setKeyProvider] = useState("openai");
    const [keySmartRoute, setKeySmartRoute] = useState(false);
    const [keyExpiryMode, setKeyExpiryMode] = useState("never");
    const [keyCustomExpiry, setKeyCustomExpiry] = useState<Dayjs | null>(null);
    const [keyQuantity, setKeyQuantity] = useState(1);
    const [keyUnlimitedQuota, setKeyUnlimitedQuota] = useState(true);
    const [keyQuotaLimit, setKeyQuotaLimit] = useState(1);
    const [keyAllowedModels, setKeyAllowedModels] = useState<string[]>([]);
    const [keyAllowedIPs, setKeyAllowedIPs] = useState("");
    const [revealedSecrets, setRevealedSecrets] = useState<{ name: string; secret: string }[]>([]);
    const [editingKey, setEditingKey] = useState<ApiKeySummary | null>(null);
    const [editName, setEditName] = useState("");
    const [editGroup, setEditGroup] = useState("");
    const [editModels, setEditModels] = useState<string[]>([]);
    const [editIPs, setEditIPs] = useState("");
    const [keySaving, setKeySaving] = useState(false);
    const [selectedKeyIds, setSelectedKeyIds] = useState<string[]>([]);
    const [bulkDeleting, setBulkDeleting] = useState(false);

    const load = useCallback(async () => {
        if (!accessToken) return;
        setLoading(true);
        setError("");
        try {
            const result = await fetchCreditOverview(accessToken);
            if (useUserStore.getState().token === accessToken) setData(result);
        }
        catch (reason) { if (useUserStore.getState().token === accessToken) setError(reason instanceof Error ? reason.message : "读取控制台数据失败"); }
        finally { if (useUserStore.getState().token === accessToken) setLoading(false); }
    }, [accessToken]);

    const loadKeys = useCallback(async () => {
        if (!accessToken) { setKeys([]); setKeysLoading(false); return; }
        setKeysLoading(true);
        setKeysError("");
        try {
            const result = await fetchApiKeys(accessToken);
            if (useUserStore.getState().token === accessToken) setKeys(result.items);
        } catch (reason) {
            if (useUserStore.getState().token === accessToken) setKeysError(reason instanceof Error ? reason.message : "读取 API 密钥失败");
        } finally {
            if (useUserStore.getState().token === accessToken) setKeysLoading(false);
        }
    }, [accessToken]);

    useEffect(() => { setData(null); setKeys([]); setRevealedSecrets([]); void load(); }, [load]);
    useEffect(() => {
        if (!accessToken) { doneNavigationProgress(); return; }
        if (loading || keysLoading) startNavigationProgress();
        else doneNavigationProgress();
    }, [accessToken, loading, keysLoading]);
    useEffect(() => { if (active === "api-keys") void loadKeys(); else setRevealedSecrets([]); }, [active, loadKeys]);

    const t = (key: Parameters<typeof consoleText>[1]) => consoleText(locale, key);
    const groups = useMemo(() => (pricingGroups || []).map((group) => ({ value: group.id, label: `${group.name}（×${group.ratio}）` })), [pricingGroups]);
    const sections = [
        { id: "overview" as const, label: t("dashboard.overviewSection"), icon: BarChart3, available: true },
        { id: "analytics" as const, label: t("dashboard.analyticsSection"), icon: Activity, available: true },
        { id: "api-keys" as const, label: t("dashboard.apiKeys"), icon: KeyRound, available: true },
        { id: "usage-logs" as const, label: t("dashboard.usageLogs"), icon: ScrollText, available: true },
        { id: "audit-logs" as const, label: t("dashboard.auditLogs"), icon: ShieldCheck, available: true },
        { id: "credits" as const, label: t("nav.credits"), icon: Wallet, available: true },
        { id: "profile" as const, label: t("nav.profile"), icon: UserRound, available: true },
    ];

    // 密钥表格列：名称 / 状态 / API 密钥 / 额度 / 分组 / 模型 / IP 限制 / 创建时间 / 操作
    const keyColumns: TableColumnsType<ApiKeySummary> = [
        {
            title: "名称",
            dataIndex: "name",
            width: 110,
            render: (value: string) => <span className="font-medium">{value || "-"}</span>,
        },
        {
            title: "状态",
            dataIndex: "active",
            width: 80,
            render: (active: boolean) => (active ? <Tag color="green">已启用</Tag> : <Tag>已停用</Tag>),
        },
        {
            title: "API 密钥",
            dataIndex: "prefix",
            width: 190,
            render: (prefix: string, item) => (
                <span className="inline-flex items-center gap-1">
                    <code className="whitespace-nowrap text-xs text-stone-500">{prefix}*********</code>
                    <Tooltip title="复制前缀">
                        <Button type="text" size="small" icon={<Copy size={13} />} onClick={() => copyText(prefix, locale === "zh-CN" ? "前缀已复制" : "Prefix copied")} />
                    </Tooltip>
                </span>
            ),
        },
        {
            title: "额度",
            dataIndex: "quotaLimit",
            width: 120,
            render: (_: number, item) => {
                const limit = Number(item.quotaLimit) || 0;
                if (limit <= 0) return <span className="text-xs text-stone-500">无限制</span>;
                const used = Math.max(0, Number(item.quotaUsed) || 0);
                const left = Math.max(0, limit - used);
                const percent = Math.max(0, Math.min(100, Math.round((left / limit) * 1000) / 10));
                const barColor = percent > 60 ? "#52c41a" : percent >= 10 ? "#faad14" : "#f5222d";
                return (
                    <span className={cn("inline-flex flex-col gap-1", percent < 10 && "text-red-600")}>
                        <span className="text-xs">${formatCredits(left)} <span className="text-stone-500">${formatCredits(limit)}</span></span>
                        <span className="h-1 w-20 overflow-hidden rounded-full bg-stone-200 dark:bg-stone-700">
                            <span className="block h-full rounded-full" style={{ width: `${percent}%`, backgroundColor: barColor }} />
                        </span>
                    </span>
                );
            },
        },
        {
            title: "分组",
            dataIndex: "group",
            width: 150,
            render: (_: string, item) => {
                if (item.smartRoute) return <Tag color="blue">智能路由</Tag>;
                const ids = item.groups?.length ? item.groups : item.group ? [item.group] : [];
                return (
                    <span className="inline-flex flex-wrap items-center gap-1">
                        {ids.map((id) => {
                            const group = pricingGroups?.find((g) => g.id === id);
                            return (
                                <span key={id} className="inline-flex items-center gap-1">
                                    <span className="text-xs text-sky-600">{group?.name || id}</span>
                                    <Tag color="blue" className="m-0">{group ? `${group.ratio}x` : "-"}</Tag>
                                </span>
                            );
                        })}
                    </span>
                );
            },
        },
        {
            title: "模型",
            dataIndex: "allowedModels",
            width: 70,
            render: (models?: string[]) => <span className="text-xs text-stone-500">{models?.length ? `${models.length} 个` : "无限制"}</span>,
        },
        {
            title: "IP 限制",
            dataIndex: "allowedIPs",
            width: 70,
            render: (ips?: string[]) => <span className="text-xs text-stone-500">{ips?.length ? `${ips.length} 条` : "无限制"}</span>,
        },
        {
            title: "创建时间",
            dataIndex: "createdAt",
            width: 85,
            render: (value: string) => <span className="text-xs text-stone-500">{value ? new Date(value).toLocaleDateString(locale) : "-"}</span>,
        },
        {
            title: "操作",
            key: "actions",
            width: 75,
            fixed: "right",
            render: (_: unknown, item) => (
                <span className="inline-flex items-center gap-1">
                    <Tooltip title="编辑">
                        <Button type="text" size="small" icon={<Pencil size={14} />} onClick={() => startEditKey(item)} />
                    </Tooltip>
                    <Popconfirm
                        title={item.active ? "确定停用此密钥？停用后调用将失败。" : "确定删除此密钥？删除后不可恢复。"}
                        okText={item.active ? "停用" : "删除"}
                        cancelText="取消"
                        okButtonProps={{ danger: true, loading: revokingId === item.id }}
                        onConfirm={() => void deleteKey(item.id)}
                    >
                        <Tooltip title={item.active ? "停用" : "删除"}>
                            <Button type="text" size="small" danger icon={<Trash2 size={14} className="text-red-600" />} disabled={!!revokingId} />
                        </Tooltip>
                    </Popconfirm>
                </span>
            ),
        },
    ];

    const current = sections.find((item) => item.id === active);
    if (!current) notFound();

    async function createKey() {
        if (!accessToken || !keyName.trim() || keyCreating) return;
        if (!keySmartRoute && !keyGroups.length) { setKeysError("请选择调用分组"); return; }
        let expiresAt = "";
        if (keyExpiryMode === "custom") {
            if (!keyCustomExpiry || !keyCustomExpiry.isAfter(dayjs())) { setKeysError("请选择未来的到期时间"); return; }
            expiresAt = keyCustomExpiry.toISOString();
        } else if (keyExpiryMode === "1h") expiresAt = dayjs().add(1, "hour").toISOString();
        else if (keyExpiryMode === "1d") expiresAt = dayjs().add(1, "day").toISOString();
        else if (keyExpiryMode === "1mo") expiresAt = dayjs().add(1, "month").toISOString();
        const allowedIPs = keyAllowedIPs.split(/[\n,]+/).map((item) => item.trim()).filter(Boolean);
        setKeyCreating(true);
        setKeysError("");
        try {
            const created = await createApiKey(accessToken, {
                name: keyName.trim(),
                group: keySmartRoute ? "auto" : keyGroups[0] || "",
                groups: keySmartRoute ? [] : keyGroups,
                provider: keyProvider,
                smartRoute: keySmartRoute,
                expiresAt,
                quantity: keyQuantity,
                quotaLimit: keyUnlimitedQuota ? 0 : keyQuotaLimit,
                allowedModels: keyAllowedModels,
                allowedIPs,
            });
            if (useUserStore.getState().token !== accessToken) return;
            const items = created.items?.length ? created.items : [created];
            setRevealedSecrets(items.map((item) => ({ name: item.name, secret: item.secret })));
            setKeyModalOpen(false);
            await loadKeys();
        } catch (reason) {
            setKeysError(reason instanceof Error ? reason.message : "创建 API 密钥失败");
        } finally {
            setKeyCreating(false);
        }
    }

    function startEditKey(item: ApiKeySummary) {
        setEditingKey(item);
        setEditName(item.name || "");
        setEditGroup(item.group || "");
        setEditModels(item.allowedModels || []);
        setEditIPs((item.allowedIPs || []).join("\n"));
        setKeysError("");
    }

    async function saveKey() {
        if (!accessToken || !editingKey || keySaving) return;
        setKeySaving(true);
        setKeysError("");
        try {
            await updateApiKey(accessToken, editingKey.id, {
                name: editName.trim(),
                group: editGroup,
                allowedModels: editModels,
                allowedIPs: editIPs.split(/[\n,]+/).map((item) => item.trim()).filter(Boolean),
            });
            setEditingKey(null);
            await loadKeys();
            message.success(locale === "zh-CN" ? "密钥已更新" : "API key updated");
        } catch (reason) {
            setKeysError(reason instanceof Error ? reason.message : "更新 API 密钥失败");
        } finally {
            setKeySaving(false);
        }
    }

    async function bulkDelete() {
        if (!accessToken || bulkDeleting || !selectedKeyIds.length) return;
        setBulkDeleting(true);
        setKeysError("");
        try {
            const result = await bulkDeleteApiKeys(accessToken, selectedKeyIds);
            const removed = new Set(selectedKeyIds);
            setKeys((list) => list.filter((item) => !removed.has(item.id) || item.active));
            setSelectedKeyIds([]);
            await loadKeys();
            const skipped = result.skipped?.length ?? 0;
            message.success(locale === "zh-CN" ? `已删除 ${result.deleted} 个密钥` + (skipped ? `，${skipped} 个启用中已跳过` : "") : `Deleted ${result.deleted} keys`);
        } catch (reason) {
            setKeysError(reason instanceof Error ? reason.message : "批量删除失败");
        } finally {
            setBulkDeleting(false);
        }
    }

    async function deleteKey(id: string) {
        if (!accessToken || revokingId) return;
        const target = keys.find((item) => item.id === id);
        const wasActive = target?.active !== false;
        setRevokingId(id);
        setKeysError("");
        try {
            // 启用中 → 停用；已停用 → 物理删除（后端按状态分流）。
            await revokeApiKey(accessToken, id);
            if (wasActive) {
                setKeys((list) => list.map((item) => (item.id === id ? { ...item, active: false } : item)));
                message.success(locale === "zh-CN" ? "密钥已撤销" : "API key revoked");
            } else {
                setKeys((list) => list.filter((item) => item.id !== id));
                message.success(locale === "zh-CN" ? "密钥已删除" : "API key deleted");
            }
        } catch (reason) {
            setKeysError(reason instanceof Error ? reason.message : "撤销 API 密钥失败");
        } finally {
            setRevokingId("");
        }
    }

    return (
        <main className="h-full overflow-y-auto">
            <div className="mx-auto max-w-[1440px] px-5 py-7 sm:px-7">
                <header className="mb-6 flex flex-wrap items-end justify-between gap-4">
                    <div><div className="mb-2 flex items-center gap-2 text-sm text-stone-500"><BarChart3 className="size-4" />{t("nav.console")}</div><h1 className="text-2xl font-semibold text-stone-900 dark:text-stone-100">{current.label}</h1><p className="mt-1 text-sm text-stone-500">{t("dashboard.subtitle")}</p></div>
                    <Button icon={<RefreshCw size={15} />} onClick={() => { void load(); if (active === "api-keys") void loadKeys(); void useConfigStore.getState().loadPublicSettings(); }} loading={loading || (active === "api-keys" && keysLoading)}>{locale === "zh-CN" ? "刷新" : "Refresh"}</Button>
                </header>
                {error ? <Alert className="mb-5" type="error" showIcon title={error} action={<Button size="small" onClick={() => void load()}>{t("wallet.retry")}</Button>} /> : null}
                <div className="flex flex-col gap-6 lg:flex-row">
                    <nav aria-label={t("nav.console")} className="flex shrink-0 gap-1 overflow-x-auto border-b pb-2 lg:sticky lg:top-0 lg:w-44 lg:flex-col lg:self-start lg:border-b-0 lg:pb-0 lg:pr-3">
                        <span className="hidden px-3 py-2 text-xs text-muted-foreground lg:block">{locale === "zh-CN" ? "常规" : "General"}</span>
                        {sections.map(({ id, label, icon: Icon, available }) => (
                            <Link
                                key={id}
                                href={"/dashboard/" + id}
                                aria-current={active === id ? "page" : undefined}
                                className={cn(
                                    "flex h-10 shrink-0 items-center gap-2.5 rounded-md px-3 text-sm transition",
                                    active === id ? "bg-stone-100 font-medium text-stone-950 dark:bg-stone-800 dark:text-white" : "text-stone-600 hover:bg-stone-50 dark:text-stone-300 dark:hover:bg-stone-900",
                                    !available && "cursor-not-allowed text-stone-400 hover:bg-transparent dark:text-stone-600",
                                )}
                            >
                                <Icon className="size-4 shrink-0" />
                                <span className="whitespace-nowrap">{label}</span>
                            </Link>
                        ))}
                    </nav>
                    <div className="min-w-0 flex-1">
                        {active === "overview" ? (
                            <section aria-label={t("dashboard.overviewSection")} className="space-y-5">
                                <SummaryCards data={data} loading={loading} />
                                <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_20rem]">
                                    <div className="space-y-5">
                                        <div className="rounded-2xl border bg-card p-5">
                                            <h2 className="text-base font-semibold">{locale === "zh-CN" ? "开始创作" : "Start creating"}</h2>
                                            <p className="mt-1 text-sm text-muted-foreground">{locale === "zh-CN" ? "选模型、准备算力，在画布里开始你的下一幅作品。" : "Choose a model, add credits and start your next work on the canvas."}</p>
                                            <div className="mt-5 grid gap-3 sm:grid-cols-3">
                                                {[{ href: "/market", icon: BarChart3, title: locale === "zh-CN" ? "浏览模型" : "Explore models", description: locale === "zh-CN" ? "查看模型与分组价格" : "Models and group pricing" }, { href: "/dashboard/credits", icon: CreditSymbol, title: t("dashboard.goCredits"), description: locale === "zh-CN" ? "选购卡密或使用兑换码" : "Buy or redeem a code" }, { href: "/canvas", icon: ArrowUpRight, title: locale === "zh-CN" ? "打开画布" : "Open canvas", description: locale === "zh-CN" ? "创建并管理你的作品" : "Create and manage your work" }].map(({ href, icon: Icon, title, description }, index) => <Link key={href} href={href} className="group rounded-xl border bg-background/60 p-4 transition hover:bg-muted/60"><span className="flex items-center justify-between"><Icon className="size-5 text-muted-foreground" /><span className="text-xs text-muted-foreground">0{index + 1}</span></span><span className="mt-4 block text-sm font-medium">{title}</span><span className="mt-1 block text-xs leading-5 text-muted-foreground">{description}</span></Link>)}
                                            </div>
                                        </div>
                                        <div className="rounded-2xl border bg-card p-5">
                                            <div className="mb-4 flex items-center justify-between gap-3"><h2 className="text-base font-semibold">{locale === "zh-CN" ? "账户信息" : "Account information"}</h2><Link href="/dashboard/profile" className="text-sm text-muted-foreground hover:text-foreground"><Settings2 size={16} /></Link></div>
                                            <dl className="grid gap-4 text-sm sm:grid-cols-2"><div><dt className="text-xs text-muted-foreground">{t("dashboard.group")}</dt><dd className="mt-1.5 font-medium">{pricingGroups?.find((group) => group.id === selectedGroup)?.name || selectedGroup}</dd></div><div><dt className="text-xs text-muted-foreground">{t("profile.email")}</dt><dd className="mt-1.5 break-all">{user?.email || "—"}</dd></div></dl>
                                            <p className="mt-4 text-xs text-muted-foreground">{t("profile.groupHelp")}</p>
                                        </div>
                                        <div className="overflow-hidden rounded-2xl border bg-card"><div className="p-5 pb-2"><h2 className="text-base font-semibold">{locale === "zh-CN" ? "常见问答" : "Frequently asked questions"}</h2><p className="mt-1 text-xs text-muted-foreground">{locale === "zh-CN" ? "充值、分组与接口使用说明" : "Top-ups, billing groups and API access"}</p></div><Collapse ghost items={[{ key: "redeem", label: locale === "zh-CN" ? "购买后如何到账？" : "How are purchases credited?", children: locale === "zh-CN" ? "在小铺新窗口购买后，复制订单内的兑换码，到算力页面的「兑换码」中手动兑换。支付订单不会自动增加本站余额。" : "Buy in the external shop, then redeem the code on the Credits page. External payments do not add credits automatically." }, { key: "group", label: locale === "zh-CN" ? "如何切换计费分组？" : "How do billing groups work?", children: t("profile.groupHelp") }, { key: "keys", label: locale === "zh-CN" ? "如何使用 API 密钥？" : "How do API keys work?", children: locale === "zh-CN" ? "密钥创建后完整内容只显示一次；列表保留前缀。每把密钥按创建时选择的计费分组调用模型。" : "The full key is shown once after creation; the list only keeps its prefix. Each key uses the billing group selected at creation."}]} /></div>
                                    </div>
                                    <div className="space-y-5 self-start">
                                        <AnnouncementsPanel />
                                        <aside className="overflow-hidden rounded-2xl border bg-card"><div className="flex items-center justify-between border-b p-5"><h2 className="text-sm font-semibold">{t("dashboard.activity")}</h2><Link href="/dashboard/usage-logs" className="text-xs text-muted-foreground hover:text-foreground">{locale === "zh-CN" ? "查看全部" : "View all"}</Link></div><div className="p-5">{loading && !data ? <Skeleton active paragraph={{ rows: 4 }} /> : data?.recentCreditLogs.length ? <div className="space-y-5">{data.recentCreditLogs.slice(0, 5).map((item) => <div key={item.id} className="flex justify-between gap-3"><div className="min-w-0"><p className="truncate text-sm">{logTitle(item)}</p><p className="mt-1 text-xs text-muted-foreground">{new Date(item.createdAt).toLocaleDateString(locale)}</p></div><span className={cn("shrink-0 text-sm font-semibold tabular-nums", item.amount >= 0 ? "text-emerald-600" : "text-foreground")}>{item.amount > 0 ? "+" : ""}{formatCredits(item.amount)}</span></div>)}</div> : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t("dashboard.activityEmpty")} />}</div></aside>
                                    </div>
                                </div>
                            </section>
                        ) : null}
                        {active === "analytics" ? <AnalyticsCharts data={data} loading={loading} /> : null}
                        {active === "credits" ? (
                            <section aria-label={t("nav.credits")} className="space-y-6">
                                <RechargePanel />
                                <BillingPreferences />
                            </section>
                        ) : null}
                        {active === "profile" ? (
                            <section aria-label={t("nav.profile")} className="space-y-6">
                                <ProfileSummary />
                                <PackagePlans />
                                <BillingPreferences />
                            </section>
                        ) : null}
                        {active === "api-keys" ? (
                            <section aria-label={t("dashboard.apiKeys")}>
                                {keysError ? <Alert className="mb-4" type="error" showIcon title={keysError} action={<Button size="small" onClick={() => void loadKeys()}>{t("wallet.retry")}</Button>} /> : null}
                                <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
                                    <div><h2 className="text-base font-semibold text-stone-900 dark:text-stone-100">{t("dashboard.apiKeys")}</h2><p className="mt-1 text-xs text-stone-500">{t("dashboard.apiKeysEmpty")}</p></div>
                                    <span className="flex flex-wrap items-center gap-2">
                                    <Button type="primary" icon={<Plus size={15} />} onClick={() => { setKeyGroups([selectedGroup]); setKeyProvider("openai"); setKeySmartRoute(false); setKeyExpiryMode("never"); setKeyCustomExpiry(null); setKeyQuantity(1); setKeyUnlimitedQuota(true); setKeyQuotaLimit(1); setKeyAllowedModels([]); setKeyAllowedIPs(""); setKeyModalOpen(true); }}>{t("dashboard.apiKeyCreate")}</Button>
                                    {selectedKeyIds.length ? (
                                        <Popconfirm
                                            title={`确定删除选中的 ${selectedKeyIds.length} 个已停用密钥？删除后不可恢复。`}
                                            okText="删除"
                                            cancelText="取消"
                                            okButtonProps={{ danger: true, loading: bulkDeleting }}
                                            onConfirm={() => void bulkDelete()}
                                        >
                                            <Button danger icon={<Trash2 size={15} />} loading={bulkDeleting}>删除所选（{selectedKeyIds.length}）</Button>
                                        </Popconfirm>
                                    ) : null}
                                    </span>
                                </div>
                                {keysLoading ? <Skeleton active paragraph={{ rows: 3 }} /> : keys.length ? (
                                    <Table<ApiKeySummary>
                                        rowKey="id"
                                        size="small"
                                        dataSource={keys}
                                        pagination={false}
                                        scroll={{ x: 950 }}
                                        locale={{ emptyText: t("dashboard.apiKeyEmpty") }}
                                        columns={keyColumns}
                                        rowSelection={{
                                            selectedRowKeys: selectedKeyIds,
                                            onChange: (keysSelected) => setSelectedKeyIds(keysSelected as string[]),
                                            getCheckboxProps: (record) => ({ disabled: record.active, name: record.name }),
                                        }}
                                    />
                                ) : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t("dashboard.apiKeyEmpty")} />}
                                <Modal
                                    width={640}
                                    title={locale === "zh-CN" ? "创建 API 密钥" : "Create API key"}
                                    open={keyModalOpen}
                                    onCancel={() => { if (!keyCreating) { setKeyModalOpen(false); setKeyName(""); } }}
                                    onOk={createKey}
                                    confirmLoading={keyCreating}
                                    cancelButtonProps={{ disabled: keyCreating }}
                                    okText={locale === "zh-CN" ? "创建" : "Create"}
                                    cancelText={locale === "zh-CN" ? "取消" : "Cancel"}
                                    okButtonProps={{ disabled: !keyName.trim() || (!keySmartRoute && (!keyGroups.length || keyGroups.some((group) => !group))) }}
                                >
                                    <div className="space-y-5 py-2">
                                        <div>
                                            <div className="mb-1.5 text-sm font-medium text-stone-700 dark:text-stone-200">{locale === "zh-CN" ? "名称" : "Name"}</div>
                                            <Input value={keyName} onChange={(event) => setKeyName(event.target.value)} placeholder={locale === "zh-CN" ? "输入名称" : "Enter a name"} maxLength={80} />
                                        </div>
                                        <div>
                                            <div className="mb-1.5 text-sm font-medium text-stone-700 dark:text-stone-200">{locale === "zh-CN" ? "提供商" : "Provider"}</div>
                                            <div className="grid grid-cols-3 gap-2">
                                                {[{ id: "anthropic", label: "Anthropic", Icon: Bot }, { id: "openai", label: "OpenAI", Icon: Sparkles }, { id: "other", label: "其他", Icon: Globe }].map(({ id, label, Icon }) => (
                                                    <button key={id} type="button" onClick={() => setKeyProvider(id)} className={cn("flex h-16 flex-col items-center justify-center gap-1 rounded-xl border text-xs transition", keyProvider === id ? "border-emerald-500 bg-emerald-50 text-emerald-700 dark:bg-emerald-950/30 dark:text-emerald-300" : "border-stone-200 bg-white text-stone-600 hover:border-stone-300 dark:border-stone-700 dark:bg-stone-900 dark:text-stone-300")}>
                                                        <Icon className="size-5" />
                                                        <span>{label}</span>
                                                    </button>
                                                ))}
                                            </div>
                                        </div>
                                        <div>
                                            <div className="mb-1.5 flex items-center justify-between gap-3">
                                                <span className="text-sm font-medium text-stone-700 dark:text-stone-200">{locale === "zh-CN" ? "分组" : "Group"}</span>
                                                <span className="flex items-center gap-2 text-xs text-stone-500"><span>{locale === "zh-CN" ? "智能路由" : "Smart route"}</span><Switch size="small" checked={keySmartRoute} onChange={setKeySmartRoute} /></span>
                                            </div>
                                            {keySmartRoute ? (
                                                <div className="rounded-md border border-dashed border-stone-300 px-3 py-2 text-xs text-stone-500 dark:border-stone-700">开启后不固定分组，按模型和分组倍率自动路由。</div>
                                            ) : (
                                                <div className="space-y-1.5">
                                                    {keyGroups.map((group, index) => (
                                                        <div key={index}>
                                                            {index > 0 ? <div className="my-1 flex items-center gap-2 pl-2 text-xs text-stone-400"><ArrowDown size={14} /><span>{locale === "zh-CN" ? "上一个不可用时自动切到此分组" : "Fallback when the previous group fails"}</span></div> : null}
                                                            <div className="flex items-center gap-2">
                                                                <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-stone-100 text-[11px] font-medium text-stone-500 dark:bg-stone-800">{index === 0 ? (locale === "zh-CN" ? "主" : "1") : index + 1}</span>
                                                                <Select
                                                                    className="min-w-0 flex-1"
                                                                    value={group || undefined}
                                                                    onChange={(value) => setKeyGroups((list) => list.map((item, i) => (i === index ? value : item)))}
                                                                    options={groups.filter((option) => !keyGroups.includes(option.value) || option.value === group)}
                                                                    placeholder={index === 0 ? (locale === "zh-CN" ? "选择主力分组" : "Select primary group") : (locale === "zh-CN" ? "选择兜底分组" : "Select fallback group")}
                                                                    showSearch
                                                                    optionFilterProp="label"
                                                                />
                                                                {keyGroups.length > 1 ? <Button type="text" size="small" danger icon={<Trash2 size={13} />} onClick={() => setKeyGroups((list) => list.filter((_, i) => i !== index))} /> : null}
                                                            </div>
                                                        </div>
                                                    ))}
                                                    {keyGroups.length < 5 ? <Button type="dashed" block size="small" icon={<Plus size={13} />} onClick={() => setKeyGroups((list) => [...list, ""])}>{locale === "zh-CN" ? "新增兜底分组" : "Add fallback group"}</Button> : null}
                                                </div>
                                            )}
                                            <div className="mt-1 text-xs text-stone-500">{locale === "zh-CN" ? "按顺序尝试：上一个分组不可用时自动切到下一个，全部不可用才报错。最多 5 个分组。" : "Groups are tried in order; the next is used when the previous fails. Up to 5 groups."}</div>
                                        </div>
                                        <div>
                                            <div className="mb-1.5 text-sm font-medium text-stone-700 dark:text-stone-200">{locale === "zh-CN" ? "过期时间" : "Expiration"}</div>
                                            <div className="flex gap-2">
                                                <Select className="min-w-0 flex-1" value={keyExpiryMode} onChange={setKeyExpiryMode} options={[{ value: "never", label: "永不过期" }, { value: "1h", label: "1 小时" }, { value: "1d", label: "1 天" }, { value: "1mo", label: "1 个月" }, { value: "custom", label: "自定义时间" }]} />
                                                {keyExpiryMode === "custom" ? <DatePicker className="min-w-0 flex-1" showTime value={keyCustomExpiry} onChange={setKeyCustomExpiry} disabledDate={(current) => current.isBefore(dayjs().startOf("day"))} /> : null}
                                            </div>
                                        </div>
                                        <div>
                                            <div className="mb-1.5 text-sm font-medium text-stone-700 dark:text-stone-200">{locale === "zh-CN" ? "数量" : "Quantity"}</div>
                                            <InputNumber className="w-full" min={1} max={20} precision={0} value={keyQuantity} onChange={(value) => setKeyQuantity(Number(value) || 1)} />
                                            <div className="mt-1 text-xs text-stone-500">一次性创建多个密钥时，名称会自动添加序号后缀。</div>
                                        </div>
                                        <div className="rounded-xl border border-stone-200 p-3 dark:border-stone-700">
                                            <div className="flex items-start justify-between gap-3">
                                                <div>
                                                    <div className="text-sm font-medium text-stone-700 dark:text-stone-200">{locale === "zh-CN" ? "额度设置" : "Quota"}</div>
                                                    <div className="mt-0.5 text-xs text-stone-500">{locale === "zh-CN" ? "设置该密钥可消耗的算力点上限" : "Limit credits this key can spend"}</div>
                                                </div>
                                                <div className="flex shrink-0 items-center gap-2 text-xs text-stone-500"><span>{locale === "zh-CN" ? "无限配额" : "Unlimited"}</span><Switch checked={keyUnlimitedQuota} onChange={setKeyUnlimitedQuota} /></div>
                                            </div>
                                            {!keyUnlimitedQuota ? <InputNumber className="mt-3 w-full" min={0.000001} step={0.1} value={keyQuotaLimit} onChange={(value) => setKeyQuotaLimit(Number(value) || 0)} addonAfter="算力点" /> : null}
                                        </div>
                                        <Collapse
                                            ghost
                                            items={[{
                                                key: "advanced",
                                                label: <span className="text-sm font-medium text-stone-700 dark:text-stone-200">{locale === "zh-CN" ? "高级设置" : "Advanced"}</span>,
                                                children: (
                                                    <div className="space-y-4">
                                                        <div>
                                                            <div className="mb-1.5 text-xs font-medium text-stone-600 dark:text-stone-300">{locale === "zh-CN" ? "模型限制" : "Allowed models"}</div>
                                                            <Select mode="multiple" allowClear className="w-full" value={keyAllowedModels} onChange={setKeyAllowedModels} options={availableModels.map((model) => ({ value: model, label: model }))} placeholder="留空表示允许所有模型" maxTagCount="responsive" showSearch optionFilterProp="label" />
                                                            <div className="mt-1 text-xs text-stone-500">限制此密钥可使用的模型，留空表示允许所有。</div>
                                                        </div>
                                                        <div>
                                                            <div className="mb-1.5 text-xs font-medium text-stone-600 dark:text-stone-300">{locale === "zh-CN" ? "IP 白名单（支持 CIDR 表达式）" : "IP allowlist (CIDR supported)"}</div>
                                                            <Input.TextArea rows={4} value={keyAllowedIPs} onChange={(event) => setKeyAllowedIPs(event.target.value)} placeholder={"每行一个 IP，留空表示不限制\n例如：203.0.113.10\n10.0.0.0/8"} />
                                                            <div className="mt-1 text-xs text-stone-500">请勿过度信任此功能，IP 可能被伪造，建议配合网关使用。</div>
                                                        </div>
                                                    </div>
                                                ),
                                            }]}
                                        />
                                    </div>
                                </Modal>
                                <Modal
                                    title={locale === "zh-CN" ? "请立即复制密钥" : "Copy your API key now"}
                                    open={revealedSecrets.length > 0}
                                    onCancel={() => setRevealedSecrets([])}
                                    maskClosable={false}
                                    footer={<Button type="primary" onClick={() => setRevealedSecrets([])}>{locale === "zh-CN" ? "完成" : "Done"}</Button>}
                                >
                                    <Alert className="mb-3" type="warning" showIcon title={locale === "zh-CN" ? "完整密钥只显示这一次，请妥善保存。关闭后无法再次查看。" : "The full key is shown only once. Save it now; it cannot be viewed again after closing."} />
                                    <div className="max-h-80 space-y-3 overflow-y-auto pr-1">
                                        {revealedSecrets.map((item, index) => (
                                            <div key={item.name + index}>
                                                <div className="mb-1 text-xs text-stone-500">{item.name}</div>
                                                <div className="flex gap-2"><Input readOnly value={item.secret} /><Button icon={<Copy size={14} />} onClick={() => copyText(item.secret, locale === "zh-CN" ? "密钥已复制" : "API key copied")}>{t("dashboard.apiKeyCopy")}</Button></div>
                                            </div>
                                        ))}
                                    </div>
                                    {revealedSecrets.length > 1 ? <Button className="mt-3 w-full" onClick={() => copyText(revealedSecrets.map((item) => item.secret).join("\n"), "全部密钥已复制")}>复制全部密钥</Button> : null}
                                </Modal>
                                <Modal
                                    title="编辑 API 密钥"
                                    open={!!editingKey}
                                    onCancel={() => { if (!keySaving) setEditingKey(null); }}
                                    onOk={() => void saveKey()}
                                    confirmLoading={keySaving}
                                    okText="保存"
                                    cancelText="取消"
                                    destroyOnHidden
                                >
                                    <div className="space-y-4 py-2">
                                        <div>
                                            <div className="mb-1 text-xs text-stone-500">名称</div>
                                            <Input value={editName} maxLength={191} onChange={(event) => setEditName(event.target.value)} placeholder="密钥名称" />
                                        </div>
                                        <div>
                                            <div className="mb-1 text-xs text-stone-500">调用分组</div>
                                            {editingKey?.packageKey ? (
                                                <Tag color="blue">{pricingGroups?.find((g) => g.id === editingKey.group)?.name || editingKey.group}（套餐密钥固定）</Tag>
                                            ) : (
                                                <Select
                                                    className="w-full"
                                                    value={editGroup || undefined}
                                                    onChange={setEditGroup}
                                                    options={groups}
                                                    placeholder="选择调用分组"
                                                />
                                            )}
                                        </div>
                                        <div>
                                            <div className="mb-1 text-xs text-stone-500">模型限制（留空=无限制）</div>
                                            <Select
                                                className="w-full"
                                                mode="multiple"
                                                value={editModels}
                                                onChange={setEditModels}
                                                options={availableModels.map((name) => ({ label: name, value: name }))}
                                                placeholder="不限制模型"
                                                maxTagCount="responsive"
                                            />
                                        </div>
                                        <div>
                                            <div className="mb-1 text-xs text-stone-500">IP 白名单（每行或逗号分隔，留空=无限制）</div>
                                            <Input.TextArea value={editIPs} onChange={(event) => setEditIPs(event.target.value)} rows={3} placeholder="例如 1.2.3.4 或 10.0.0.0/24" />
                                        </div>
                                    </div>
                                </Modal>
                            </section>
                        ) : null}
                        {active === "usage-logs" ? (
                            <section aria-label={t("dashboard.usageLogs")}>
                                <div className="mb-4 flex flex-wrap items-center justify-between gap-4"><div><h2 className="text-base font-semibold text-stone-900 dark:text-stone-100">{t("dashboard.activity")}</h2><p className="mt-1 text-xs text-stone-500">{t("dashboard.usageLogNote")}</p></div><Link href="/dashboard/credits" className="text-sm text-sky-600 hover:text-sky-700">{t("dashboard.goCredits")}</Link></div>
                                {loading && !data ? <Skeleton active paragraph={{ rows: 4 }} /> : data?.recentCreditLogs.length ? <div className="divide-y divide-stone-200 dark:divide-stone-800">{data.recentCreditLogs.map((item) => <div key={item.id} className="flex flex-wrap items-center justify-between gap-x-5 gap-y-2 py-3"><div className="min-w-0"><div className="truncate text-sm font-medium text-stone-800 dark:text-stone-200">{logTitle(item)}</div><div className="mt-1 text-xs text-stone-500">{new Date(item.createdAt).toLocaleString(locale)}{modelFromExtra(item.extra) ? ` · ${modelFromExtra(item.extra)}` : ""}</div></div><span className={`shrink-0 text-sm font-semibold tabular-nums ${item.amount >= 0 ? "text-emerald-600" : "text-stone-700 dark:text-stone-300"}`}>{item.amount > 0 ? "+" : ""}{formatCredits(item.amount)}</span></div>)}</div> : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t("dashboard.activityEmpty")} />}
                            </section>
                        ) : null}
                        {active === "audit-logs" ? (
                            <section aria-label={t("dashboard.auditLogs")}>
                                <h2 className="mb-2 text-base font-semibold text-stone-900 dark:text-stone-100">{t("dashboard.auditLogs")}</h2>
                                <p className="text-sm text-stone-500">{t("dashboard.auditEmpty")}</p>
                            </section>
                        ) : null}
                    </div>
                </div>
                <footer className="mt-8 border-t pt-4 text-center text-xs leading-6 text-muted-foreground">Frontend design and development by <a href="https://github.com/QuantumNous/new-api" target="_blank" rel="noopener noreferrer" className="underline underline-offset-2">New API contributors.</a><span className="mx-2">·</span><a href="https://github.com/yangqi1309134997-coder/new-api-hcnsec" target="_blank" rel="noopener noreferrer" className="underline underline-offset-2">{locale === "zh-CN" ? "参考源码" : "Reference source"}</a><span className="mx-2">·</span><a href="/licenses/new-api.txt" target="_blank" rel="noopener noreferrer" className="underline underline-offset-2">AGPL-3.0</a></footer>
            </div>
        </main>
    );
}