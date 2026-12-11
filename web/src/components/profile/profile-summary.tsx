"use client";

import { useEffect, useState } from "react";
import { Avatar } from "antd";
import { CreditCard, Mail, UserRound } from "lucide-react";

import { consoleText } from "@/lib/console-locale";
import { fetchCreditOverview, type CreditOverview } from "@/services/api/credits";
import { useConsolePreferences } from "@/stores/use-console-preferences";
import { useUserStore } from "@/stores/use-user-store";

const formatCredits = (value: number) => value.toLocaleString("zh-CN", { maximumFractionDigits: 6 });

export function ProfileSummary() {
    const locale = useConsolePreferences((state) => state.locale);
    const t = (key: Parameters<typeof consoleText>[1]) => consoleText(locale, key);
    const user = useUserStore((state) => state.user);
    const token = useUserStore((state) => state.token);
    const [overview, setOverview] = useState<CreditOverview | null>(null);

    useEffect(() => {
        if (!token) return;
        let active = true;
        fetchCreditOverview(token)
            .then((summary) => { if (active) setOverview(summary); })
            .catch(() => { if (active) setOverview(null); });
        return () => { active = false; };
    }, [token, user?.id]);

    const avatarText = (user?.displayName || user?.username || "U").slice(0, 1).toUpperCase();

    return (
        <section className="flex flex-wrap items-center gap-4 border-b border-stone-200 pb-6 dark:border-stone-800">
            <Avatar size={56} src={user?.avatarUrl || undefined}>{avatarText}</Avatar>
            <div className="min-w-48 flex-1">
                <div className="text-lg font-semibold text-stone-900 dark:text-stone-100">{user?.displayName || user?.username}</div>
                <div className="mt-1 text-sm text-stone-500">@{user?.username}</div>
                <div className="mt-1 flex items-center gap-1.5 text-sm text-stone-500"><Mail className="size-3.5" />{user?.email || "—"}</div>
            </div>
            <div className="grid w-full grid-cols-3 gap-3 sm:w-auto">
                {[
                    { label: t("profile.balance"), value: overview?.balance ?? user?.credits ?? 0, icon: CreditCard },
                    { label: t("profile.totalSpent"), value: overview?.totalSpent ?? 0, icon: CreditCard },
                    { label: t("profile.calls"), value: overview?.totalCalls ?? 0, icon: UserRound },
                ].map(({ label, value, icon: Icon }) => (
                    <div key={label} className="min-w-0 border-l border-stone-200 pl-3 dark:border-stone-800 sm:min-w-24">
                        <div className="flex items-center gap-1.5 text-xs text-stone-500"><Icon className="size-3.5" />{label}</div>
                        <div className="mt-1 text-base font-semibold tabular-nums text-stone-900 dark:text-stone-100">{formatCredits(Number(value) || 0)}</div>
                    </div>
                ))}
            </div>
        </section>
    );
}