"use client";

import { useEffect, useId, useMemo, useState } from "react";
import { Cpu, Search } from "lucide-react";
import { Input, message, Modal } from "antd";

import { useAutoDLWorkflowNames } from "@/hooks/use-autodl-workflow";
import { isWorkflowProtocol } from "@/lib/model-channel";
import { cn } from "@/lib/utils";
import type { WorkflowRef } from "@/lib/workflow-channel";
import { filterModelsByCapability, normalizeLocalChannels, useConfigStore, type AiConfig, type ModelCapability } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";

type ModelPickerProps = {
    config: AiConfig;
    value?: string;
    channelId?: string;
    capability?: ModelCapability;
    onChange: (model: string, channelId?: string) => void;
    group?: string;
    onGroupChange?: (group: string) => void;
    workflowRef?: WorkflowRef;
    onWorkflowChange?: (ref?: WorkflowRef) => void;
    className?: string;
    fullWidth?: boolean;
    placeholder?: string;
    onMissingConfig?: () => void;
};

type PickerBase = { key: string; channelId?: string; channelName: string; protocol?: string; baseUrl?: string; groups?: string[] };
type PickerOption = (PickerBase & { model: string }) | (PickerBase & { model: ""; workflowRef: WorkflowRef; label: string });
type PricingGroup = { id: string; name: string; ratio?: number; unlockSpend?: number; sharedQuota?: number; sharedUsed?: number; models?: string[] };
type GroupOptions = { group: PricingGroup; models: PickerOption[] };

export function ModelPicker({ config, value, channelId, capability, onChange, group, onGroupChange, workflowRef, onWorkflowChange, className, fullWidth = false, placeholder = "选择模型", onMissingConfig }: ModelPickerProps) {
    const pickerId = useId();
    const [open, setOpen] = useState(false);
    const [activeGroup, setActiveGroup] = useState("");
    const [search, setSearch] = useState("");
    const token = useUserStore((state) => state.token);
    const savePreferences = useUserStore((state) => state.savePreferences);
    const userReady = useUserStore((state) => state.isReady);
    const preferredGroup = useUserStore((state) => state.user?.preferredGroup);
    const publicSettings = useConfigStore((state) => state.publicSettings);
    const workflowEnabled = Boolean(onWorkflowChange && capability && capability !== "text");
    const channelOptions = useMemo<PickerOption[]>(() => {
        const channels =
            config.channelMode === "remote"
                ? config.publicChannels.map((channel) => ({ id: channel.id, protocol: channel.protocol, name: channel.name || "云端渠道", baseUrl: channel.baseUrl, models: channel.models, groups: channel.groups, modelCapabilities: channel.modelCapabilities, workflows: channel.workflows || [] }))
                : normalizeLocalChannels(config).map((channel) => ({ id: channel.id, protocol: channel.protocol, name: channel.name || "本地渠道", baseUrl: channel.baseUrl, models: channel.models, groups: channel.groups, modelCapabilities: channel.modelCapabilities, workflows: channel.workflowSummaries || [] }));
        const filtered = channels.filter((channel) => !isWorkflowProtocol(channel.protocol || "")).flatMap((channel) => filterModelsByCapability(channel.models ?? [], capability, channel.protocol || "", channel.modelCapabilities).map((model) => ({ key: `${channel.id}::${model}`, channelId: channel.id, channelName: channel.name, protocol: channel.protocol, baseUrl: channel.baseUrl, groups: channel.groups, model })));
        if (!workflowEnabled || !token) return filtered;
        const scope = config.channelMode === "remote" ? "system" : "personal";
        return [...filtered, ...channels.flatMap((channel) => isWorkflowProtocol(channel.protocol || "") ? channel.workflows.filter((entry) => entry.enabled && entry.capability === capability && entry.provider === channel.protocol).map((entry) => {
            const ref: WorkflowRef = { scope, channelId: channel.id || "", kind: entry.kind, workflowId: entry.workflowId };
            return { key: `workflow:${JSON.stringify([ref.scope, ref.channelId, ref.kind, ref.workflowId])}`, channelId: channel.id, channelName: channel.name, protocol: channel.protocol, baseUrl: channel.baseUrl, groups: channel.groups, model: "", workflowRef: ref, label: entry.title || entry.workflowId };
        }) : [])];
    }, [capability, config, token, workflowEnabled]);
    const groupOptions = useMemo<GroupOptions[]>(() => {
        const configured = (publicSettings?.modelChannel?.pricing?.groups || []) as PricingGroup[];
        const groups = new Map<string, PricingGroup>();
        for (const group of configured) groups.set(group.id, group);
        for (const option of channelOptions) {
            for (const id of option.groups?.length ? option.groups : ["default"]) {
                if (!groups.has(id)) groups.set(id, { id, name: id === "default" ? "默认分组" : id, ratio: 1 });
            }
        }
        const options = Array.from(groups.values()).map((group) => ({
            group,
            models: channelOptions.filter((option) => {
                const optionGroups = option.groups?.length ? option.groups : ["default"];
                if (!optionGroups.includes(group.id)) return false;
                if (group.models?.length && (!("model" in option) || !group.models.includes(option.model))) return false;
                return true;
            }),
        })).filter((item) => item.models.length > 0);
        // 默认分组是兜底路由，不在选择器里展示；只有完全没有具体分组时才回退到它。
        const visible = options.filter((item) => item.group.id !== "default");
        return visible.length ? visible : options;
    }, [channelOptions, publicSettings]);
    const modelLabel = useAutoDLWorkflowNames(channelOptions);
    const currentOption = useMemo<PickerOption | undefined>(() => {
        if (workflowRef && workflowEnabled) return channelOptions.find((item) => "workflowRef" in item && item.key === `workflow:${JSON.stringify([workflowRef.scope, workflowRef.channelId, workflowRef.kind, workflowRef.workflowId])}`);
        if (!value) return undefined;
        return channelOptions.find((item) => item.model === value && item.channelId === channelId) || channelOptions.find((item) => item.model === value);
    }, [channelId, channelOptions, value, workflowEnabled, workflowRef]);
    const current = workflowRef && workflowEnabled ? (currentOption && "label" in currentOption ? currentOption.label : "") : value || "";
    const activeGroupID = group || preferredGroup;
    const currentGroup = groupOptions.find((item) => item.group.id === activeGroupID && item.models.some((option) => option.key === currentOption?.key)) || groupOptions.find((item) => item.models.some((option) => option.key === currentOption?.key));
    const selectedGroup = groupOptions.find((item) => item.group.id === activeGroup) || groupOptions[0];
    const filteredModels = (selectedGroup?.models || []).filter((option) => {
        const keyword = search.trim().toLowerCase();
        if (!keyword) return true;
        return ("workflowRef" in option ? option.label : option.model).toLowerCase().includes(keyword) || option.model.toLowerCase().includes(keyword) || option.channelName.toLowerCase().includes(keyword);
    });

    useEffect(() => {
        if (workflowRef && workflowEnabled) {
            const workflowOptionsReady = workflowRef.scope === "system" ? publicSettings !== null : config.workflowSyncTouched === true;
            if (token && userReady && workflowOptionsReady && !currentOption && channelOptions.some((item) => !("workflowRef" in item))) onWorkflowChange?.(undefined);
            return;
        }
        if (value && currentOption?.channelId && !("workflowRef" in currentOption) && channelId !== currentOption.channelId) onChange(value, currentOption.channelId);
    }, [channelId, channelOptions, config.workflowSyncTouched, currentOption, onChange, onWorkflowChange, publicSettings, token, userReady, value, workflowEnabled, workflowRef]);

    useEffect(() => {
        const closeOtherPicker = (event: Event) => {
            if ((event as CustomEvent<string>).detail !== pickerId) setOpen(false);
        };
        window.addEventListener("model-picker-open", closeOtherPicker);
        return () => window.removeEventListener("model-picker-open", closeOtherPicker);
    }, [pickerId]);

    const openPicker = () => {
        if (!channelOptions.length && config.channelMode === "local") { onMissingConfig?.(); return; }
        setActiveGroup(currentGroup?.group.id || groupOptions[0]?.group.id || "");
        setSearch("");
        window.dispatchEvent(new CustomEvent("model-picker-open", { detail: pickerId }));
        setOpen(true);
    };

    const choose = async (option: PickerOption) => {
        const groupID = selectedGroup?.group.id;
        if (token && groupID && useUserStore.getState().user?.preferredGroup !== groupID) {
            try {
                await savePreferences({ preferredGroup: groupID });
            } catch (error) {
                message.error(error instanceof Error ? error.message : "切换分组失败");
                return;
            }
        }
        if (groupID && groupID !== "default") onGroupChange?.(groupID);
        if ("workflowRef" in option) onWorkflowChange?.(option.workflowRef);
        else { onChange(option.model, option.channelId); if (workflowRef) onWorkflowChange?.(undefined); }
        setOpen(false);
    };

    const triggerLabel = current ? (currentGroup ? `${currentGroup.group.name} · ${modelLabel(current, currentOption) || current}` : modelLabel(current, currentOption) || current) : placeholder;

    return (
        <>
            <button
                type="button"
                onClick={openPicker}
                onMouseDown={(event) => event.stopPropagation()}
                onPointerDown={(event) => event.stopPropagation()}
                title={triggerLabel}
                className={cn(
                    "canvas-composer-model-picker flex h-8 w-fit max-w-full items-center gap-2 rounded-full border border-input bg-transparent px-3 text-sm font-normal shadow-sm transition-colors hover:bg-muted/50",
                    fullWidth ? "w-full min-w-0 justify-start" : "min-w-[9rem] justify-start",
                    className,
                )}
            >
                <ModelIcon model={current} />
                <span className="canvas-model-picker-text min-w-0 flex-1 truncate text-left">{triggerLabel}</span>
            </button>
            <Modal
                open={open}
                onCancel={() => setOpen(false)}
                footer={null}
                width={620}
                title={null}
                zIndex={1400}
                styles={{ body: { padding: 0 } }}
                className="model-picker-modal"
            >
                <div className="flex h-[440px] overflow-hidden rounded-xl border border-border/60 bg-popover">
                    <aside className="w-52 shrink-0 overflow-y-auto border-r border-border/60 bg-muted/25 p-2">
                        <div className="px-2 pb-2 pt-1 text-xs font-medium text-muted-foreground">模型分组</div>
                        {groupOptions.map(({ group, models }) => (
                            <button
                                key={group.id}
                                type="button"
                                onClick={() => { setActiveGroup(group.id); setSearch(""); }}
                                className={cn("mb-1 flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-sm transition", selectedGroup?.group.id === group.id ? "bg-background font-medium text-foreground shadow-sm" : "text-muted-foreground hover:bg-background/70")}
                            >
                                <span className="min-w-0">
                                    <span className="block truncate">{group.name}</span>
                                    <span className="mt-0.5 block text-[10px] font-normal text-muted-foreground">{group.unlockSpend ? `满 ${group.unlockSpend} 解锁` : `${models.length} 个模型`}{group.sharedQuota ? ` · 剩余 ${Math.max(0, group.sharedQuota - (group.sharedUsed || 0))}/${group.sharedQuota}` : ""}</span>
                                </span>
                                {group.ratio && group.ratio !== 1 ? <span className="shrink-0 text-[10px]">×{group.ratio}</span> : null}
                            </button>
                        ))}
                    </aside>
                    <div className="flex min-w-0 flex-1 flex-col">
                        <div className="border-b border-border/60 p-3">
                            <Input allowClear prefix={<Search className="size-3.5 text-muted-foreground" />} value={search} onChange={(event) => setSearch(event.target.value)} placeholder="搜索模型..." />
                        </div>
                        <div className="flex-1 overflow-y-auto p-2">
                            {filteredModels.length ? filteredModels.map((option) => (
                                <button
                                    key={option.key}
                                    type="button"
                                    onClick={() => choose(option)}
                                    className={cn("mb-0.5 flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-sm transition", option.key === currentOption?.key ? "bg-primary/10 font-medium text-foreground" : "text-foreground/85 hover:bg-muted/70")}
                                >
                                    <ModelIcon model={"workflowRef" in option ? option.workflowRef.workflowId : option.model} />
                                    <span className="min-w-0 flex-1 truncate">{"workflowRef" in option ? `工作流 · ${option.label}` : modelLabel(option.model, option)}</span>
                                    <span className="max-w-28 shrink-0 truncate text-[10px] text-muted-foreground">{option.channelName}</span>
                                    {option.key === currentOption?.key ? <span className="text-primary">✓</span> : null}
                                </button>
                            )) : <div className="px-3 py-10 text-center text-sm text-muted-foreground">没有匹配的模型</div>}
                        </div>
                    </div>
                </div>
            </Modal>
        </>
    );
}

function ModelIcon({ model }: { model: string }) {
    const icon = resolveModelIcon(model);
    return icon ? <img src={icon} alt="" className="size-4 shrink-0 dark:invert" /> : <Cpu className="size-4 shrink-0 opacity-70" />;
}

function resolveModelIcon(model: string) {
    const name = model.toLowerCase();
    if (name.includes("claude") || name.includes("anthropic")) return "/icons/claude.svg";
    if (name.includes("gemini") || name.includes("google")) return "/icons/gemini.svg";
    if (name.includes("gpt") || name.includes("openai")) return "/icons/openai.svg";
    if (name.includes("grok")) return "/icons/grok.svg";
    if (name.includes("deepseek")) return "/icons/deepseek.svg";
    if (name.includes("glm")) return "/icons/glm.svg";
    return "";
}
