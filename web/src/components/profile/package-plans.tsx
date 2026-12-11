"use client";

import { useCallback, useEffect, useState } from "react";
import { App, Button, Empty, Modal, Progress, Tag } from "antd";
import dayjs from "dayjs";

import { fetchPackages, purchasePackage, type PackageList, type PackagePlan } from "@/services/api/packages";
import { createApiKey, fetchApiKeys, revokeApiKey, type ApiKeySummary } from "@/services/api/api-keys";
import { useUserStore } from "@/stores/use-user-store";

const formatCredits = (value: number) => "¥" + (Number(value) || 0).toLocaleString("zh-CN", { maximumFractionDigits: 4 });
const formatDateTime = (value: string) => (value && dayjs(value).isValid() ? dayjs(value).format("YYYY-MM-DD HH:mm") : "—");

const planSummary = (plan: PackagePlan) => {
    const total = plan.creditsPerPeriod * plan.periodCount;
    if (plan.periodCount <= 1) return "有效期 " + plan.validDays + " 天，共 " + formatCredits(total) + " 额度";
    return "有效期 " + plan.validDays + " 天，每 " + plan.periodDays + " 天 " + formatCredits(plan.creditsPerPeriod) + "（共 " + formatCredits(total) + "），当周用完不累计";
};

export function PackagePlans({ embedded = false }: { embedded?: boolean }) {
    const { message } = App.useApp();
    const token = useUserStore((state) => state.token);
    const setSession = useUserStore((state) => state.setSession);
    const [data, setData] = useState<PackageList | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState("");
    const [open, setOpen] = useState(false);
    const [buying, setBuying] = useState("");
    const [packageKeys, setPackageKeys] = useState<ApiKeySummary[]>([]);
    const [newSecret, setNewSecret] = useState("");

    const load = useCallback(async () => {
        if (!token) { setLoading(false); return; }
        setLoading(true);
        setError("");
        try {
            setData(await fetchPackages(token));
            const keys = await fetchApiKeys(token);
            setPackageKeys((keys.items || []).filter((item) => item.packageKey));
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : "读取套餐失败");
        } finally {
            setLoading(false);
        }
    }, [token]);

    useEffect(() => { void load(); }, [load]);

    async function createPackageKey() {
        if (!token) return;
        try {
            const created = await createApiKey(token, { name: "套餐专用密钥", packageKey: true });
            setNewSecret(created.secret);
            message.success("套餐密钥已创建，仅可用于 GPT生图 分组");
            await load();
        } catch (reason) {
            message.error(reason instanceof Error ? reason.message : "创建密钥失败");
        }
    }

    async function removePackageKey(id: string) {
        if (!token) return;
        try {
            await revokeApiKey(token, id);
            await load();
        } catch (reason) {
            message.error(reason instanceof Error ? reason.message : "操作失败");
        }
    }

    async function buy(planKey: string) {
        if (!token || buying) return;
        setBuying(planKey);
        try {
            const result = await purchasePackage(token, planKey);
            const nextUser = (result as unknown as { user?: never }).user;
            if (nextUser) setSession(token, nextUser);
            message.success("购买成功，套餐已生效");
            setOpen(false);
            await load();
        } catch (reason) {
            message.error(reason instanceof Error ? reason.message : "购买失败");
        } finally {
            setBuying("");
        }
    }

    if (!token) return null;

    const active = (data?.items || []).filter((item) => !item.expired);
    const activeKeys = new Set(active.map((item) => item.planKey));

    return (
        <section className="max-w-2xl border-t border-stone-200 pt-6 dark:border-stone-800">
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
                    <div className="mb-4 grid gap-3 sm:grid-cols-3">
                        <div className="rounded-lg border border-stone-200 p-3 dark:border-stone-800">
                            <div className="text-xs text-stone-500">本周套餐用量</div>
                            <div className="mt-1 text-lg font-semibold">{formatCredits(data.weekUsed)}</div>
                        </div>
                        <div className="rounded-lg border border-stone-200 p-3 dark:border-stone-800">
                            <div className="text-xs text-stone-500">近 30 天套餐用量</div>
                            <div className="mt-1 text-lg font-semibold">{formatCredits(data.monthUsed)}</div>
                        </div>
                        <div className="rounded-lg border border-stone-200 p-3 dark:border-stone-800">
                            <div className="text-xs text-stone-500">生效中套餐</div>
                            <div className="mt-1 text-lg font-semibold">{data.activeCount}</div>
                        </div>
                    </div>
                    {active.length ? (
                        <div className="space-y-3">
                            {active.map((item) => {
                                const percent = item.periodCredits > 0 ? Math.min(100, Math.round((item.periodUsed / item.periodCredits) * 1000) / 10) : 0;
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
                                        <div className="mt-2 flex items-center gap-3">
                                            <Progress className="mb-0 flex-1" percent={percent} showInfo={false} size="small" strokeColor={percent >= 90 ? "#f5222d" : percent >= 40 ? "#faad14" : "#52c41a"} />
                                            <span className="shrink-0 text-xs">剩余 {formatCredits(item.periodLeft)} / {formatCredits(item.periodCredits)}</span>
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
            {embedded ? null : <Modal title="选择套餐" open={open} onCancel={() => setOpen(false)} footer={null} destroyOnHidden>
                <p className="mb-3 text-xs text-stone-500">套餐使用钱包余额支付，单独计费；仅限「GPT生图」分组调用，周额度用完自动改扣钱包。</p>
                <div className="space-y-3">
                    {(data?.plans || []).map((plan) => {
                        const owned = activeKeys.has(plan.key);
                        return (
                            <div key={plan.key} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-stone-200 p-3 dark:border-stone-800">
                                <div className="min-w-0">
                                    <div className="font-medium">{plan.name} · {formatCredits(plan.price)}</div>
                                    <div className="mt-1 text-xs text-stone-500">{planSummary(plan)}</div>
                                </div>
                                <Button type="primary" disabled={owned} loading={buying === plan.key} onClick={() => void buy(plan.key)}>
                                    {owned ? "有效期内" : "购买"}
                                </Button>
                            </div>
                        );
                    })}
                </div>
            </Modal>}
        </section>
    );
}