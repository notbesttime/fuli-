"use client";

import { useMemo, useState } from "react";
import { Search } from "lucide-react";
import { Input, message, Modal } from "antd";

import { canvasThemes } from "@/lib/canvas-theme";
import { useConfigStore } from "@/stores/use-config-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";

type CanvasModelSelectProps = {
    value: string;
    options: string[];
    onChange: (value: string) => void;
    title?: string;
    placeholder?: string;
    emptyText?: string;
    compact?: boolean;
    hideTitle?: boolean;
    onAddModel?: () => void;
};

type PricingGroup = { id: string; name: string; ratio?: number; unlockSpend?: number; sharedQuota?: number; sharedUsed?: number; models?: string[] };

// 画布助手内的模型选择：左侧分组、右侧模型、可搜索；选择分组会同步账号调用分组。
export function CanvasModelSelect({ value, options, onChange, title = "模型", placeholder = "选择模型", emptyText = "暂无可用模型，请先在后台「模型与价格」开放", compact = false, hideTitle = false, onAddModel }: CanvasModelSelectProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const publicSettings = useConfigStore((state) => state.publicSettings);
    const token = useUserStore((state) => state.token);
    const user = useUserStore((state) => state.user);
    const savePreferences = useUserStore((state) => state.savePreferences);
    const [open, setOpen] = useState(false);
    const [activeGroup, setActiveGroup] = useState("");
    const [search, setSearch] = useState("");
    const groups = useMemo(() => {
        const configured = (publicSettings?.modelChannel?.pricing?.groups || []) as PricingGroup[];
        const map = new Map<string, PricingGroup>();
        for (const group of configured) map.set(group.id, group);
        const channels = publicSettings?.modelChannel?.channels || [];
        const result = Array.from(map.values()).map((group) => ({
            group,
            models: options.filter((model) => {
                if (group.models?.length && !group.models.includes(model)) return false;
                const bound = channels.filter((channel) => (channel.models || []).includes(model));
                if (!bound.length) return group.id === "default";
                return bound.some((channel) => (channel.groups?.length ? channel.groups : ["default"]).includes(group.id));
            }),
        })).filter((item) => item.models.length > 0);
        // 默认分组是兜底路由，不在选择器里展示；只有完全没有具体分组时才回退到它。
        const visible = result.filter((item) => item.group.id !== "default");
        if (visible.length) return visible;
        if (!result.length && options.length) result.push({ group: { id: "default", name: "默认分组", ratio: 1 }, models: options });
        return result;
    }, [options, publicSettings]);
    const current = groups.find((item) => item.group.id === user?.preferredGroup && item.models.includes(value))?.group.id || groups.find((item) => item.models.includes(value))?.group.id || user?.preferredGroup || groups[0]?.group.id || "";
    const selectedGroup = groups.find((item) => item.group.id === activeGroup) || groups.find((item) => item.group.id === current) || groups[0];
    const filtered = (selectedGroup?.models || []).filter((model) => !search.trim() || model.toLowerCase().includes(search.trim().toLowerCase()));
    if (!options.length) {
        return (
            <div className="space-y-1.5">
                <div className="text-xs font-medium" style={{ color: theme.node.muted }}>{title}</div>
                <div className="text-xs leading-4" style={{ color: theme.node.muted }}>{emptyText}</div>
            </div>
        );
    }
    const choose = async (model: string) => {
        const groupID = selectedGroup?.group.id;
        if (token && groupID && useUserStore.getState().user?.preferredGroup !== groupID) {
            try { await savePreferences({ preferredGroup: groupID }); }
            catch (error) { message.error(error instanceof Error ? error.message : "切换分组失败"); return; }
        }
        onChange(model);
        setOpen(false);
    };
    return (
        <div className="space-y-1.5">
            {hideTitle ? null : <div className="text-[11px] font-medium" style={{ color: theme.node.muted }}>{title}</div>}
            <button
                type="button"
                onClick={() => { setActiveGroup(current); setSearch(""); setOpen(true); }}
                className={compact ? "flex h-8 w-full items-center justify-between gap-2 rounded-full border px-2.5 text-left text-[11px]" : "flex h-8 w-full items-center justify-between gap-2 rounded-md border px-2.5 text-left text-[11px]"}
                style={{ borderColor: theme.node.border, color: theme.node.text, background: theme.node.panel }}
                title={value || placeholder}
            >
                <span className="truncate">{value || placeholder}</span>
                <span className="max-w-[46%] truncate text-[9px] opacity-50">{groups.find((item) => item.group.id === current)?.group.name || ""}</span>
            </button>
            <Modal open={open} onCancel={() => setOpen(false)} footer={null} width={560} title={null} zIndex={1500} styles={{ body: { padding: 0 } }}>
                <div className="flex h-[420px] overflow-hidden rounded-xl border border-border/60 bg-popover">
                    <aside className="w-48 shrink-0 overflow-y-auto border-r border-border/60 bg-muted/25 p-2">
                        <div className="px-2 pb-2 pt-1 text-xs font-medium text-muted-foreground">模型分组</div>
                        {groups.map(({ group, models }) => (
                            <button key={group.id} type="button" onClick={() => { setActiveGroup(group.id); setSearch(""); }} className={`mb-1 flex w-full flex-col gap-0.5 rounded-lg px-2.5 py-2 text-left text-sm transition ${selectedGroup?.group.id === group.id ? "bg-background font-medium shadow-sm" : "text-muted-foreground hover:bg-background/70"}`}>
                                <span className="truncate">{group.name}</span>
                                <span className="text-[10px] font-normal text-muted-foreground">{group.unlockSpend ? `满 ${group.unlockSpend} 解锁` : `${models.length} 个模型`}{group.sharedQuota ? ` · 剩余 ${Math.max(0, group.sharedQuota - (group.sharedUsed || 0))}/${group.sharedQuota}` : ""}</span>
                            </button>
                        ))}
                    </aside>
                    <div className="flex min-w-0 flex-1 flex-col">
                        <div className="border-b border-border/60 p-3"><Input allowClear prefix={<Search className="size-3.5 text-muted-foreground" />} value={search} onChange={(event) => setSearch(event.target.value)} placeholder="搜索模型..." /></div>
                        <div className="flex-1 overflow-y-auto p-2">
                            {filtered.length ? filtered.map((model) => (
                                <button key={model} type="button" onClick={() => void choose(model)} className={`mb-0.5 flex w-full items-center rounded-lg px-2.5 py-2 text-left text-sm transition ${model === value ? "bg-primary/10 font-medium" : "hover:bg-muted/70"}`}>
                                    <span className="min-w-0 flex-1 truncate">{model}</span>
                                    {model === value ? <span className="text-primary">✓</span> : null}
                                </button>
                            )) : <div className="px-3 py-10 text-center text-sm text-muted-foreground">没有匹配的模型</div>}
                        </div>
                    </div>
                </div>
                {onAddModel ? <div className="border-t border-border/60 px-3 py-2 text-right"><button type="button" className="text-xs text-muted-foreground hover:text-foreground" onClick={() => { setOpen(false); onAddModel(); }}>＋ 添加模型 / 接入自己的 API</button></div> : null}
            </Modal>
        </div>
    );
}
