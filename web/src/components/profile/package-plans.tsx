"use client";

import { useCallback, useEffect, useState, type CSSProperties } from "react";
import { App, Button, Empty, Modal, Tag, theme } from "antd";
import dayjs from "dayjs";

import { fetchPackages, purchasePackage, type PackageList, type PackagePlan } from "@/services/api/packages";
import { createApiKey, fetchApiKeys, revokeApiKey, type ApiKeySummary } from "@/services/api/api-keys";
import { useUserStore } from "@/stores/use-user-store";
import styles from "@/components/recharge/recharge.module.css";

const formatCredits = (value: number) => "¥" + (Number(value) || 0).toLocaleString("zh-CN", { maximumFractionDigits: 4 });
const formatDateTime = (value: string) => (value && dayjs(value).isValid() ? dayjs(value).format("YYYY-MM-DD HH:mm") : "—");
// 进度条按已用比例变色：未满 40% 绿、40% 起黄、90% 起红。
// 进度条按「剩余」比例填充：满额度时满格绿色，消耗越多越短并变黄/红。
const remainingColor = (leftPercent: number) => (leftPercent > 60 ? "#52c41a" : leftPercent >= 10 ? "#faad14" : "#f5222d");

const planCreditsText = (plan: PackagePlan) => {
    const total = plan.creditsPerPeriod * plan.periodCount;
    if (plan.periodCount <= 1) return "共 " + formatCredits(total) + " 算力点";
    return "每 " + plan.periodDays + " 天 " + formatCredits(plan.creditsPerPeriod) + " 算力点（共 " + formatCredits(total) + "）";
};

const planMetaText = (plan: PackagePlan) => {
    const parts = ["有效期 " + plan.validDays + " 天", "仅限 GPT生图 分组"];
    if (plan.periodCount > 1) parts.push("当周用完不累计");
    return parts.join(" · ");
};

// 套餐卡片：与充值档位共用同一套样式，避免两套 UI 割裂。
export function PackagePlanCards({ plans, ownedKeys, buying, onBuy }: { plans: PackagePlan[]; ownedKeys: Set<string>; buying: string; onBuy: (key: string) => void }) {
    return (
        <div className={styles.tierGrid}>
            {plans.map((plan) => {
                const active = ownedKeys.has(plan.key);
                return (
                    <div key={plan.key} className={styles.tier}>
                        <div className={styles.tierCard}>
                            <span className={styles.amount}><span>¥</span>{plan.price}</span>
                            <span className={styles.credits}><strong>{plan.name}</strong></span>
                            <span className={styles.planCredits}>{planCreditsText(plan)}</span>
                            <span className={styles.planMeta}>{planMetaText(plan)}</span>
                            <span className={styles.selection}>
                                <Button type="primary" size="small" loading={buying === plan.key} onClick={() => onBuy(plan.key)}>
                                    {active ? "续费 / 叠加" : "购买"}
                                </Button>
                            </span>
                        </div>
                    </div>
                );
            })}
        </div>
    );
}

export function PackagePlans({ embedded = false }: { embedded?: boolean }) {
    const { token } = theme.useToken();
    const { message } = App.useApp();
    const tokenValue = useUserStore((state) => state.token);
    const setSession = useUserStore((state) => state.setSession);
    const [data, setData] = useState<PackageList | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState("");
    const [open, setOpen] = useState(false);
    const [buying, setBuying] = useState("");
    const [packageKeys, setPackageKeys] = useState<ApiKeySummary[]>([]);
    const [newSecret, setNewSecret] = useState("");

    const load = useCallback(async () => {
        if (!tokenValue) { setLoading(false); return; }
        setLoading(true);
        setError("");
        try {
            setData(await fetchPackages(tokenValue));
            const keys = await fetchApiKeys(tokenValue);
            setPackageKeys((keys.items || []).filter((item) => item.packageKey));
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : "读取套餐失败");
        } finally {
            setLoading(false);
        }
    }, [tokenValue]);

    useEffect(() => { void load(); }, [load]);

    async function createPackageKey() {
        if (!tokenValue) return;
        try {
            const created = await createApiKey(tokenValue, { name: "套餐专用密钥", packageKey: true });
            setNewSecret(created.secret);
            message.success("套餐密钥已创建，仅可用于 GPT生图 分组");
            await load();
        } catch (reason) {
            message.error(reason instanceof Error ? reason.message : "创建密钥失败");
        }
    }

    async function removePackageKey(id: string) {
        if (!tokenValue) return;
        try {
            await revokeApiKey(tokenValue, id);
            await load();
        } catch (reason) {
            message.error(reason instanceof Error ? reason.message : "操作失败");
        }
    }

    async function buy(planKey: string) {
        if (!tokenValue || buying) return;
        setBuying(planKey);
        try {
            const result = await purchasePackage(tokenValue, planKey);
            const nextUser = (result as unknown as { user?: never }).user;
            if (nextUser) setSession(tokenValue, nextUser);
            message.success("购买成功，套餐已生效");
            setOpen(false);
            await load();
        } catch (reason) {
            message.error(reason instanceof Error ? reason.message : "购买失败");
        } finally {
            setBuying("");
        }
    }

    if (!tokenValue) return null;

    // 主题变量：与充值卡片共用同一套样式，嵌入任何容器都能正确着色。
    const themeVars = {
        "--recharge-bg": token.colorBgContainer,
        "--recharge-bg-soft": token.colorFillQuaternary,
        "--recharge-text": token.colorText,
        "--recharge-muted": token.colorTextSecondary,
        "--recharge-border": token.colorBorderSecondary,
        "--recharge-primary": token.colorPrimary,
        "--recharge-primary-text": token.colorPrimaryText,
        "--recharge-selected": token.colorPrimaryBg,
        "--recharge-on-primary": token.colorTextLightSolid,
    } as CSSProperties;

    const active = (data?.items || []).filter((item) => !item.expired);
    const activeKeys = new Set(active.map((item) => item.planKey));
    const usageRows = [
        { label: "本周套餐用量", value: formatCredits(data?.weekUsed ?? 0) },
        { label: "近 30 天套餐用量", value: formatCredits(data?.monthUsed ?? 0) },
        { label: "生效中套餐", value: String(data?.activeCount ?? 0) },
    ];

    return (
        <section className="max-w-2xl border-t border-stone-200 pt-6 dark:border-stone-800" style={themeVars}>
            {embedded ? null : (
                <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
                    <h2 className="text-base font-semibold text-stone-900 dark:text-stone-100">我的套餐</h2>
                    <Button type="primary" onClick={() => setOpen(true)}>选择套餐</Button>
                </div>
            )}
            {error ? <p className="text-sm text-red-600">{error}</p> : null}
            {loading && !data ? <p className="text-sm text-stone-500">读取中…</p> : null}
            {data ? (
                <>
                    <div className="mb-4 flex flex-wrap items-center gap-x-8 gap-y-2 rounded-lg border border-stone-200 px-4 py-3 dark:border-stone-800">
                        {usageRows.map((row) => (
                            <div key={row.label} className="flex items-baseline gap-2">
                                <span className="text-xs text-stone-500">{row.label}</span>
                                <span className="text-sm font-semibold tabular-nums">{row.value}</span>
                            </div>
                        ))}
                    </div>
                    {active.length ? (
                        <div className="space-y-3">
                            {active.map((item) => {
                                const percent = item.periodCredits > 0 ? Math.max(0, Math.min(100, Math.round((item.periodLeft / item.periodCredits) * 1000) / 10)) : 0;
                                return (
                                    <div key={item.id} className="rounded-lg border border-stone-200 p-3 dark:border-stone-800">
                                        <div className="flex flex-wrap items-center justify-between gap-2">
                                            <span className="font-medium">{item.planName}</span>
                                            <Tag color="blue">{item.group}</Tag>
                                        </div>
                                        <div className="mt-2 text-xs text-stone-500">
                                            本周期 {formatDateTime(item.periodStart)} ~ {formatDateTime(item.periodEnd)}
                                        </div>
                                        <div className="mt-1 text-xs text-stone-500">过期时间 {formatDateTime(item.expiresAt)}</div>
                                        <div className="mt-3 flex items-center gap-3">
                                            <span className="h-1.5 w-full max-w-56 overflow-hidden rounded-full bg-stone-200 dark:bg-stone-700">
                                                <span className="block h-full rounded-full transition-all" style={{ width: percent + "%", backgroundColor: remainingColor(percent) }} />
                                            </span>
                                            <span className="shrink-0 text-xs tabular-nums">剩余 {formatCredits(item.periodLeft)} / {formatCredits(item.periodCredits)}</span>
                                        </div>
                                    </div>
                                );
                            })}
                        </div>
                    ) : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无生效中的套餐" />}
                </>
            ) : null}
            <div className="mt-6 border-t border-stone-200 pt-5 dark:border-stone-800">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                    <h3 className="text-sm font-semibold text-stone-900 dark:text-stone-100">套餐独立 API 密钥</h3>
                    <Button size="small" onClick={() => void createPackageKey()}>新建套餐密钥</Button>
                </div>
                <p className="mb-3 text-xs text-stone-500">套餐密钥固定绑定「GPT生图」分组，单独计费，不消耗钱包余额。</p>
                {newSecret ? (
                    <p className="mb-3 break-all rounded border border-amber-300 bg-amber-50 p-2 text-xs dark:border-amber-700 dark:bg-amber-950">
                        密钥仅显示一次：<code>{newSecret}</code>
                    </p>
                ) : null}
                {packageKeys.length ? (
                    <div className="space-y-2">
                        {packageKeys.map((key) => (
                            <div key={key.id} className="flex flex-wrap items-center justify-between gap-2 rounded border border-stone-200 p-2 text-xs dark:border-stone-800">
                                <span className="min-w-0">{key.name} · <code>{key.prefix}…</code> · {key.group}</span>
                                <Button size="small" danger onClick={() => void removePackageKey(key.id)}>
                                    {key.active ? "停用" : "删除"}
                                </Button>
                            </div>
                        ))}
                    </div>
                ) : <p className="text-xs text-stone-500">暂无套餐密钥</p>}
            </div>
            {embedded ? null : (
                <Modal title="选择套餐" open={open} onCancel={() => setOpen(false)} footer={null} width={680} destroyOnHidden>
                    <p className="mb-3 text-xs text-stone-500">套餐使用钱包余额支付，单独计费；仅限「GPT生图」分组调用，周额度用完自动改扣钱包。</p>
                    <PackagePlanCards plans={data?.plans || []} ownedKeys={activeKeys} buying={buying} onBuy={(key) => void buy(key)} />
                </Modal>
            )}
        </section>
    );
}