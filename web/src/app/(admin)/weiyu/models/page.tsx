"use client";

import { DeleteOutlined, EditOutlined, HolderOutlined, MinusCircleOutlined, PlusOutlined, ReloadOutlined, SyncOutlined, UndoOutlined } from "@ant-design/icons";
import { ProTable, type ProColumns } from "@ant-design/pro-components";
import { Alert, Button, Card, Col, Flex, Form, Input, InputNumber, Modal, Popconfirm, Row, Select, Space, Switch, Tabs, Tag, theme, Tooltip, Typography } from "antd";
import { useEffect, useMemo, useRef, useState } from "react";

import type { AdminBillingMode, AdminModelCost, AdminModelGroup, AdminModelPriceSet, AdminModelTimePricing } from "@/services/api/admin";
import { useAdminModels } from "./use-admin-models";

const billingModeLabels: Record<string, string> = { image: "按张", second: "按秒", request: "按次", token: "按量计费" };
const billingModeOptions = [
    { label: "按张", value: "image" },
    { label: "按秒", value: "second" },
    { label: "按次", value: "request" },
    { label: "按量计费（token）", value: "token" },
];
// 常用模型标签：下拉直接选，也可以继续手动输入新标签。
const modelTagPresets = ["图像", "视频", "文本", "音频", "多模态", "可识图", "推理", "代码", "通用", "旗舰", "快速", "低价", "长文本", "中文", "工具调用"];
const modelTagOptions = modelTagPresets.map((tag) => ({ label: tag, value: tag }));
// 时段定价的星期选项，1=周一 … 7=周日，与后端口径一致。
const weekdayOptions = ["周一", "周二", "周三", "周四", "周五", "周六", "周日"].map((label, index) => ({ label, value: index + 1 }));
// 时段定价里可配置的四项价格。
const timePriceFields: { key: keyof CostPriceSetValues; label: string }[] = [
    { key: "input", label: "输入" },
    { key: "output", label: "输出" },
    { key: "cache", label: "缓存读" },
    { key: "cacheWrite", label: "缓存写" },
];

type CostTierValues = { key?: string; description?: string; maxInputTokens?: number; inputPrice?: number; outputPrice?: number; cachePrice?: number; cacheWritePrice?: number };
type CostWindowValues = { start?: string; end?: string };
type CostPriceSetValues = { input?: number; output?: number; cache?: number; cacheWrite?: number };
type CostTimePricingValues = { enabled?: boolean; timezone?: string; weekdays?: number[]; peakWindows?: CostWindowValues[]; peak?: CostPriceSetValues; offPeak?: CostPriceSetValues };
type CostFormValues = { tiers: CostTierValues[]; timePricing: CostTimePricingValues; model: string[] | string; resolution: string; billingMode: AdminBillingMode; price: number; credits: number; vendor: string; tags: string[]; desc: string; releaseDate: string; order: number; inputPrice: number; outputPrice: number; cachePrice: number; cacheWritePrice: number; officialInputPrice?: number; officialOutputPrice?: number; officialCachePrice?: number; officialCacheWritePrice?: number };

export default function AdminModelsPage() {
    const { costs, groups, creditRate, currency, modelOptions, channelModels, availableModels, defaults, isLoading, isSaving, unitsFor, saveCosts, savePricing, saveDefaults, saveAvailableModels } = useAdminModels();
    const channelModelOptions = useMemo(() => channelModels.map((model) => ({ label: model, value: model })), [channelModels]);
    const [costForm] = Form.useForm<CostFormValues>();
    const [groupForm] = Form.useForm<{ id: string; name: string; ratio: number; desc: string }>();
    const [defaultForm] = Form.useForm<{ defaultModel: string; defaultImageModel: string; defaultVideoModel: string; defaultTextModel: string; availableModels: string[] }>();
    const [costEditing, setCostEditing] = useState<{ index: number | null } | null>(null);
    const [groupEditing, setGroupEditing] = useState<{ index: number | null } | null>(null);
    const [selectedCostKeys, setSelectedCostKeys] = useState<string[]>([]);
    const [rateDraft, setRateDraft] = useState<number>(creditRate);
    const [dragIndex, setDragIndex] = useState<number | null>(null);
    const [dragOverIndex, setDragOverIndex] = useState<number | null>(null);
    const [rows, setRows] = useState<AdminModelCost[]>(costs);
    const [history, setHistory] = useState<AdminModelCost[][]>([]);
    const [saveState, setSaveState] = useState<"idle" | "saving" | "saved">("idle");
    const pendingRef = useRef<AdminModelCost[] | null>(null);
    const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const saveFnRef = useRef(saveCosts);
    const undoRef = useRef<() => void>(() => {});
    const { token } = theme.useToken();

    useEffect(() => setRateDraft(creditRate), [creditRate]);
    useEffect(() => {
        if (pendingRef.current) return;
        setRows(costs);
    }, [costs]);
    saveFnRef.current = saveCosts;
    useEffect(
        () => () => {
            if (timerRef.current) clearTimeout(timerRef.current);
            const payload = pendingRef.current;
            if (payload) {
                pendingRef.current = null;
                void saveFnRef.current(payload);
            }
        },
        [],
    );
    useEffect(() => {
        defaultForm.setFieldsValue({ ...defaults, availableModels });
        // 只在服务端值真正变化时回填，避免编辑时被每次渲染重置。
    }, [availableModels, defaultForm, defaults.defaultModel, defaults.defaultImageModel, defaults.defaultVideoModel, defaults.defaultTextModel]);

    const flushSave = async () => {
        const payload = pendingRef.current;
        if (!payload) return;
        pendingRef.current = null;
        setSaveState("saving");
        try {
            await saveCosts(payload);
            setSaveState("saved");
            setTimeout(() => setSaveState((state) => (state === "saved" ? "idle" : state)), 1500);
        } catch {
            setSaveState("idle");
        }
    };

    const commitOrder = (next: AdminModelCost[], record = true) => {
        setRows(next);
        if (record) {
            setHistory((prev) => [...prev.slice(-9), rows.map((item) => ({ ...item }))]);
            setSelectedCostKeys([]);
        }
        pendingRef.current = next.map((item, position) => ({ ...item, order: position + 1 }));
        if (timerRef.current) clearTimeout(timerRef.current);
        timerRef.current = setTimeout(() => void flushSave(), 600);
    };

    const undo = () => {
        if (!history.length) return;
        const previous = history[history.length - 1];
        setHistory(history.slice(0, -1));
        commitOrder(previous, false);
    };

    undoRef.current = undo;
    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== "z") return;
            const target = event.target as HTMLElement | null;
            if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable)) return;
            event.preventDefault();
            undoRef.current();
        };
        window.addEventListener("keydown", onKeyDown);
        return () => window.removeEventListener("keydown", onKeyDown);
    }, []);

    const openCostEditor = (index: number | null) => {
        const cost = index === null ? null : rows[index];
        costForm.setFieldsValue({
            model: cost?.model ? [cost.model] : [],
            resolution: cost?.resolution || "",
            billingMode: (cost?.billingMode as AdminBillingMode) || "image",
            price: Number(cost?.price) || 0,
            credits: Number(cost?.credits) || 0,
            vendor: cost?.vendor || "",
            tags: cost?.tags || [],
            desc: cost?.desc || "",
            releaseDate: cost?.releaseDate || "",
            order: Number(cost?.order) || 0,
            inputPrice: Number(cost?.inputPrice) || 0,
            outputPrice: Number(cost?.outputPrice) || 0,
            cachePrice: Number(cost?.cachePrice) || 0,
            cacheWritePrice: Number(cost?.cacheWritePrice) || 0,
            officialInputPrice: Number(cost?.officialInputPrice) || undefined,
            officialOutputPrice: Number(cost?.officialOutputPrice) || undefined,
            officialCachePrice: Number(cost?.officialCachePrice) || undefined,
            officialCacheWritePrice: Number(cost?.officialCacheWritePrice) || undefined,
            tiers: (cost?.tiers || []).map((tier) => ({ ...tier })),
            timePricing: {
                enabled: Boolean(cost?.timePricing?.enabled),
                timezone: cost?.timePricing?.timezone || "",
                weekdays: cost?.timePricing?.weekdays || [],
                peakWindows: (cost?.timePricing?.peakWindows || []).map((window) => ({ ...window })),
                peak: { ...(cost?.timePricing?.peak || {}) },
                offPeak: { ...(cost?.timePricing?.offPeak || {}) },
            },
        });
        setCostEditing({ index });
    };

    const submitCost = async () => {
        const values = await costForm.validateFields();
        const price = Math.max(0, Number(values.price) || 0);
        const timePricingValues = values.timePricing || {};
        const toPriceSet = (source?: CostPriceSetValues): AdminModelPriceSet => ({
            input: Math.max(0, Number(source?.input) || 0),
            output: Math.max(0, Number(source?.output) || 0),
            cache: Math.max(0, Number(source?.cache) || 0),
            cacheWrite: Math.max(0, Number(source?.cacheWrite) || 0),
        });
        // 未启用时不写入 timePricing，保持已有配置干净。
        const timePricing: AdminModelTimePricing | undefined = timePricingValues.enabled
            ? {
                  enabled: true,
                  timezone: (timePricingValues.timezone || "").trim(),
                  weekdays: (timePricingValues.weekdays || []).map((day) => Number(day)).filter((day) => day >= 1 && day <= 7),
                  peakWindows: (timePricingValues.peakWindows || [])
                      .map((window) => ({ start: (window.start || "").trim(), end: (window.end || "").trim() }))
                      .filter((window) => window.start && window.end),
                  peak: toPriceSet(timePricingValues.peak),
                  offPeak: toPriceSet(timePricingValues.offPeak),
              }
            : undefined;
        const modelName = (Array.isArray(values.model) ? values.model[0] : values.model) || "";
        const next: AdminModelCost = {
            model: String(modelName).trim(),
            resolution: (values.resolution || "").trim(),
            billingMode: values.billingMode,
            price,
            credits: price > 0 ? unitsFor(price) : Math.max(0, Number(values.credits) || 0),
            vendor: (values.vendor || "").trim(),
            tags: values.tags || [],
            desc: (values.desc || "").trim(),
            releaseDate: (values.releaseDate || "").trim(),
            order: Math.max(0, Math.floor(Number(values.order) || 0)),
            inputPrice: Math.max(0, Number(values.inputPrice) || 0),
            outputPrice: Math.max(0, Number(values.outputPrice) || 0),
            cachePrice: Math.max(0, Number(values.cachePrice) || 0),
            cacheWritePrice: Math.max(0, Number(values.cacheWritePrice) || 0),
            officialInputPrice: Math.max(0, Number(values.officialInputPrice) || 0),
            officialOutputPrice: Math.max(0, Number(values.officialOutputPrice) || 0),
            officialCachePrice: Math.max(0, Number(values.officialCachePrice) || 0),
            officialCacheWritePrice: Math.max(0, Number(values.officialCacheWritePrice) || 0),
            tiers: (values.tiers || [])
                .map((tier) => ({
                    key: (tier.key || "").trim(),
                    description: (tier.description || "").trim(),
                    maxInputTokens: Math.max(0, Math.floor(Number(tier.maxInputTokens) || 0)),
                    inputPrice: Math.max(0, Number(tier.inputPrice) || 0),
                    outputPrice: Math.max(0, Number(tier.outputPrice) || 0),
                    cachePrice: Math.max(0, Number(tier.cachePrice) || 0),
                    cacheWritePrice: Math.max(0, Number(tier.cacheWritePrice) || 0),
                }))
                .filter((tier) => tier.key),
            timePricing,
        };
        const list = costEditing?.index === null || costEditing?.index === undefined ? [...rows, next] : rows.map((item, index) => (index === costEditing.index ? next : item));
        setHistory((prev) => [...prev.slice(-9), rows.map((item) => ({ ...item }))]);
        try {
            await saveCosts(list.map((item, position) => ({ ...item, order: position + 1 })));
            setCostEditing(null);
        } catch (error) {
            console.error("保存模型价格失败", error);
        }
    };

    const removeCosts = async (indices: number[]) => {
        const removeSet = new Set(indices);
        const next = rows.filter((_, index) => !removeSet.has(index));
        setHistory((prev) => [...prev.slice(-9), rows.map((item) => ({ ...item }))]);
        setRows(next);
        await saveCosts(next.map((item, position) => ({ ...item, order: position + 1 })));
        setSelectedCostKeys([]);
    };

    const moveCostTo = (from: number, to: number) => {
        if (from === to || from < 0 || to < 0 || from >= rows.length || to >= rows.length) return;
        const list = [...rows];
        const [moved] = list.splice(from, 1);
        list.splice(to, 0, moved);
        commitOrder(list);
    };

    const openGroupEditor = (index: number | null) => {
        const group = index === null ? null : groups[index];
        groupForm.setFieldsValue({ id: group?.id || "", name: group?.name || "", ratio: Number(group?.ratio) || 1, desc: group?.desc || "" });
        setGroupEditing({ index });
    };

    const submitGroup = async () => {
        const values = await groupForm.validateFields();
        const existing = groupEditing?.index !== null && groupEditing?.index !== undefined ? groups[groupEditing.index] : undefined;
        const next: AdminModelGroup = { ...existing, id: values.id.trim(), name: (values.name || "").trim() || values.id.trim(), ratio: Math.max(0.0001, Number(values.ratio) || 1), desc: (values.desc || "").trim() };
        const list = groupEditing?.index === null || groupEditing?.index === undefined ? [...groups, next] : groups.map((item, index) => (index === groupEditing.index ? next : item));
        await savePricing({ creditRate: rateDraft, groups: list });
        setGroupEditing(null);
    };

    const removeGroup = async (index: number) => {
        await savePricing({ creditRate: rateDraft, groups: groups.filter((_, current) => current !== index) });
    };

    const costColumns: ProColumns<AdminModelCost>[] = [
        {
            title: "",
            key: "drag",
            width: 34,
            render: () => (
                <Tooltip title="按住拖拽调整顺序">
                    <HolderOutlined style={{ cursor: "grab", color: token.colorTextTertiary }} />
                </Tooltip>
            ),
        },
        { title: "模型", dataIndex: "model", width: 190, render: (_, item) => <Typography.Text strong copyable={{ text: item.model }}>{item.model}</Typography.Text> },
        { title: "分辨率", dataIndex: "resolution", width: 92, render: (_, item) => item.resolution || <Typography.Text type="secondary">-</Typography.Text> },
        { title: "计费", dataIndex: "billingMode", width: 78, render: (_, item) => <Tag>{billingModeLabels[item.billingMode || "image"] || item.billingMode}</Tag> },
        {
            title: `单价（${currency}）`,
            dataIndex: "price",
            width: 100,
            render: (_, item) => (Number(item.price) > 0 ? Number(item.price).toFixed(4) : <Typography.Text type="secondary">未设置</Typography.Text>),
        },
        {
            title: "算力点",
            dataIndex: "credits",
            width: 88,
            render: (_, item) => {
                const units = Number(item.price) > 0 ? unitsFor(Number(item.price)) : Number(item.credits) || 0;
                return <Typography.Text type="secondary">{units}</Typography.Text>;
            },
        },
        { title: "厂商", dataIndex: "vendor", width: 90, responsive: ["xl"], render: (_, item) => item.vendor || "-" },
        { title: "发布时间", dataIndex: "releaseDate", width: 100, responsive: ["xl"], render: (_, item) => item.releaseDate || <Typography.Text type="secondary">-</Typography.Text> },
        { title: "简介", dataIndex: "desc", width: 180, ellipsis: true, responsive: ["xxl"], render: (_, item) => item.desc || <Typography.Text type="secondary">-</Typography.Text> },
        {
            title: "标签",
            dataIndex: "tags",
            width: 120,
            responsive: ["xxl"],
            render: (_, item) => (
                <Space size={2} wrap>
                    {(item.tags || []).map((tag) => (
                        <Tag key={tag}>{tag}</Tag>
                    ))}
                    {!(item.tags || []).length ? <Typography.Text type="secondary">-</Typography.Text> : null}
                </Space>
            ),
        },
        {
            title: "操作",
            key: "actions",
            width: 84,
            render: (_, item, index) => (
                <Space size={2}>
                    <Button type="text" size="small" icon={<EditOutlined />} onClick={() => openCostEditor(index)} />
                    <Popconfirm title={`确认删除「${item.model}」的价格配置？`} onConfirm={() => void removeCosts([index])} okText="删除" cancelText="取消">
                        <Button type="text" size="small" danger icon={<DeleteOutlined />} />
                    </Popconfirm>
                </Space>
            ),
        },
    ];

    const groupColumns: ProColumns<AdminModelGroup>[] = [
        { title: "分组 ID", dataIndex: "id", width: 160, render: (_, item) => <Typography.Text code>{item.id}</Typography.Text> },
        { title: "名称", dataIndex: "name", width: 180 },
        { title: "倍率", dataIndex: "ratio", width: 110 },
        { title: "说明", dataIndex: "desc", render: (_, item) => item.desc || "-" },
        {
            title: "操作",
            key: "actions",
            width: 110,
            render: (_, item, index) => {
                return (
                    <Space size={2}>
                        <Button type="text" size="small" icon={<EditOutlined />} onClick={() => openGroupEditor(index)} />
                        <Tooltip title={item.id === "default" ? "默认分组不可删除" : "删除"}>
                            <Button type="text" size="small" danger disabled={item.id === "default"} icon={<DeleteOutlined />} onClick={() => void removeGroup(index)} />
                        </Tooltip>
                    </Space>
                );
            },
        },
    ];

    const selectedCostIndices = selectedCostKeys.map((key) => Number(key)).filter((index) => Number.isInteger(index) && index >= 0);

    const costTab = (
        <Flex vertical gap={12}>
            <Flex justify="space-between" align="center" gap={12} wrap>
                <Typography.Text type="secondary">
                    单价（{currency}）是计费基准，算力点 = 单价 ÷ 汇率 × 调用组倍率。单价留空（0）时可单独填算力点，此时按算力点计费。顺序按住行上下拖拽即可，松手后台自动保存，无需等待。
                </Typography.Text>
                <Space size={8}>
                    {saveState === "saving" ? <Typography.Text type="warning" style={{ fontSize: 12 }}>保存中…</Typography.Text> : null}
                    {saveState === "saved" ? <Typography.Text type="success" style={{ fontSize: 12 }}>已保存</Typography.Text> : null}
                    <Tooltip title="返回上一步配置（Ctrl+Z），最多 10 步">
                        <Button size="small" icon={<UndoOutlined />} onClick={undo} disabled={!history.length}>
                            返回{history.length ? `（${history.length}）` : ""}
                        </Button>
                    </Tooltip>
                </Space>
            </Flex>
            {selectedCostIndices.length ? (
                <Flex gap={8} align="center">
                    <Typography.Text type="secondary">已选 {selectedCostIndices.length} 项</Typography.Text>
                    <Button size="small" danger onClick={() => void removeCosts(selectedCostIndices)} loading={isSaving}>
                        批量删除
                    </Button>
                    <Button size="small" type="link" onClick={() => setSelectedCostKeys([])}>
                        取消选择
                    </Button>
                </Flex>
            ) : null}
            <ProTable<AdminModelCost>
                rowKey={(item) => String(rows.indexOf(item))}
                columns={costColumns}
                dataSource={rows}
                loading={isLoading}
                search={false}
                defaultSize="small"
                tableLayout="fixed"
                cardProps={{ variant: "borderless" }}
                onRow={(_, index) => ({
                    draggable: true,
                    onDragStart: () => setDragIndex(index ?? null),
                    onDragOver: (event) => {
                        event.preventDefault();
                        if (index !== undefined && index !== dragOverIndex) setDragOverIndex(index);
                    },
                    onDrop: (event) => {
                        event.preventDefault();
                        if (dragIndex !== null && index !== undefined) void moveCostTo(dragIndex, index);
                        setDragIndex(null);
                        setDragOverIndex(null);
                    },
                    onDragEnd: () => {
                        setDragIndex(null);
                        setDragOverIndex(null);
                    },
                    style: {
                        cursor: "move",
                        userSelect: "none",
                        opacity: dragIndex === index ? 0.45 : 1,
                        boxShadow: dragOverIndex === index && dragIndex !== index ? `inset 0 2px 0 0 ${token.colorPrimary}` : undefined,
                    },
                })}
                headerTitle={
                    <Space>
                        <Typography.Text strong>模型价格</Typography.Text>
                        <Tag>{rows.length} 条</Tag>
                        <Button size="small" type="primary" icon={<PlusOutlined />} onClick={() => openCostEditor(null)}>
                            新增模型价格
                        </Button>
                    </Space>
                }
                options={{ density: true, setting: true }}
                rowSelection={{ selectedRowKeys: selectedCostKeys, onChange: (keys) => setSelectedCostKeys(keys as string[]) }}
                pagination={{ pageSize: 50, showSizeChanger: true, showTotal: (value) => `共 ${value} 条` }}
            />
        </Flex>
    );

    const groupTab = (
        <Flex vertical gap={12}>
            <Card size="small" variant="borderless">
                <Flex gap={12} align="center" wrap>
                    <Typography.Text strong>算力点汇率</Typography.Text>
                    <InputNumber min={0.0001} step={0.1} value={rateDraft} onChange={(value) => setRateDraft(Number(value) || 1)} style={{ width: 160 }} addonAfter={currency} />
                    <Typography.Text type="secondary">1 元 = {Math.round((1 / (rateDraft || 1)) * 10000) / 10000} 算力点</Typography.Text>
                    <Button loading={isSaving} onClick={() => void savePricing({ creditRate: Math.max(0.0001, rateDraft || 1), groups })}>
                        保存汇率
                    </Button>
                </Flex>
            </Card>
            <ProTable<AdminModelGroup>
                rowKey="id"
                columns={groupColumns}
                dataSource={groups}
                loading={isLoading || isSaving}
                search={false}
                defaultSize="middle"
                tableLayout="fixed"
                cardProps={{ variant: "borderless" }}
                headerTitle={
                    <Space>
                        <Typography.Text strong>调用组倍率</Typography.Text>
                        <Tag>{groups.length} 个</Tag>
                        <Button size="small" type="primary" icon={<PlusOutlined />} onClick={() => openGroupEditor(null)}>
                            新增调用组
                        </Button>
                    </Space>
                }
                options={{ density: true, setting: true }}
                pagination={false}
            />
        </Flex>
    );

    const defaultTab = (
        <Card variant="borderless">
            <Alert
                type={channelModels.length ? "info" : "warning"}
                showIcon
                style={{ marginBottom: 16 }}
                message={
                    channelModels.length
                        ? `可用模型来自已启用渠道（当前 ${channelModels.length} 个）；下方的「可用模型」用于进一步收窄模型广场的展示范围，留空表示全部展示。`
                        : "当前没有已启用的渠道，因此没有可选模型。请先在「渠道管理」中添加并启用渠道，模型白名单与默认模型才有意义。"
                }
            />
            <Form form={defaultForm} layout="vertical" requiredMark={false}>
                <Row gutter={[16, 12]}>
                    <Col span={12}>
                        <Form.Item name="defaultModel" label="默认模型">
                            <Select allowClear showSearch options={channelModelOptions} placeholder="未设置" />
                        </Form.Item>
                    </Col>
                    <Col span={12}>
                        <Form.Item name="defaultImageModel" label="默认绘图模型">
                            <Select allowClear showSearch options={channelModelOptions} placeholder="未设置" />
                        </Form.Item>
                    </Col>
                    <Col span={12}>
                        <Form.Item name="defaultVideoModel" label="默认视频模型">
                            <Select allowClear showSearch options={channelModelOptions} placeholder="未设置" />
                        </Form.Item>
                    </Col>
                    <Col span={12}>
                        <Form.Item name="defaultTextModel" label="默认文本模型">
                            <Select allowClear showSearch options={channelModelOptions} placeholder="未设置" />
                        </Form.Item>
                    </Col>
                    <Col span={24}>
                        <Form.Item name="availableModels" label="可用模型（白名单）" extra="只能来自已启用渠道的模型；留空表示全部展示，保存后会自动与渠道模型求交集">
                            <Select mode="multiple" options={channelModelOptions} placeholder="留空 = 全部渠道模型" />
                        </Form.Item>
                    </Col>
                    <Col span={24}>
                        <Space>
                            <Button
                                icon={<SyncOutlined />}
                                loading={isSaving}
                                onClick={() => {
                                    defaultForm.setFieldsValue({ availableModels: channelModels });
                                    void saveAvailableModels(channelModels);
                                }}
                            >
                                从已启用渠道同步
                            </Button>
                            <Button
                                type="primary"
                                loading={isSaving}
                                onClick={async () => {
                                    const values = await defaultForm.validateFields();
                                    await saveDefaults({
                                        defaultModel: values.defaultModel || "",
                                        defaultImageModel: values.defaultImageModel || "",
                                        defaultVideoModel: values.defaultVideoModel || "",
                                        defaultTextModel: values.defaultTextModel || "",
                                    });
                                    await saveAvailableModels(values.availableModels || []);
                                }}
                            >
                                保存
                            </Button>
                            <Button icon={<ReloadOutlined />} onClick={() => defaultForm.setFieldsValue({ ...defaults, availableModels })}>
                                重置
                            </Button>
                        </Space>
                    </Col>
                </Row>
            </Form>
        </Card>
    );

    return (
        <main style={{ padding: 24 }}>
            <Card variant="borderless">
                <Tabs
                    defaultActiveKey="costs"
                    items={[
                        { key: "costs", label: "模型价格", children: costTab },
                        { key: "groups", label: "调用组与汇率", children: groupTab },
                        { key: "defaults", label: "默认模型", children: defaultTab },
                    ]}
                />
            </Card>

            <Modal
                title={costEditing?.index === null ? "新增模型价格" : "编辑模型价格"}
                open={Boolean(costEditing)}
                width={680}
                onCancel={() => setCostEditing(null)}
                onOk={() => void submitCost()}
                okText="保存"
                cancelText="取消"
                confirmLoading={isSaving}
                destroyOnHidden
            >
                <Form form={costForm} layout="vertical" requiredMark={false}>
                    <Row gutter={14}>
                        <Col span={14}>
                            <Form.Item name="model" label="模型名" rules={[{ required: true, message: "请输入模型名" }]}>
                                <Select mode="tags" maxCount={1} tokenSeparators={[",", " "]} options={modelOptions.map((model) => ({ label: model, value: model }))} placeholder="选择或输入模型名" />
                            </Form.Item>
                        </Col>
                        <Col span={10}>
                            <Form.Item name="resolution" label="分辨率 / 规格">
                                <Input placeholder="可选，如 1024x1024" />
                            </Form.Item>
                        </Col>
                        <Col span={10}>
                            <Form.Item name="billingMode" label="计费方式" rules={[{ required: true, message: "请选择计费方式" }]}>
                                <Select options={billingModeOptions} />
                            </Form.Item>
                        </Col>
                        <Col span={7}>
                            <Form.Item name="price" label={`单价（${currency}）`}>
                                <InputNumber min={0} step={0.01} style={{ width: "100%" }} placeholder="0 表示按算力点" />
                            </Form.Item>
                        </Col>
                        <Col span={7}>
                            <Form.Item name="credits" label="算力点（单价为 0 时生效）">
                                <InputNumber min={0} step={0.1} style={{ width: "100%" }} />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="vendor" label="厂商">
                                <Input placeholder="可选，如 OpenAI" />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="tags" label="标签">
                                <Select mode="tags" tokenSeparators={[",", " "]} options={modelTagOptions} placeholder="点选常用标签，或直接输入新标签" />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="releaseDate" label="发布时间">
                                <Input placeholder="如 2025-09-23" />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="order" label="排序（越小越靠前）">
                                <InputNumber min={0} step={1} style={{ width: "100%" }} placeholder="0 = 按发布时间" />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="inputPrice" label="标准价（官网参考）">
                                <InputNumber min={0} step={0.00001} style={{ width: "100%" }} />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="outputPrice" label="标准输出价（官网参考）">
                                <InputNumber min={0} step={0.00001} style={{ width: "100%" }} />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="cachePrice" label="标准缓存读价（官网参考）">
                                <InputNumber min={0} step={0.00001} style={{ width: "100%" }} />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="cacheWritePrice" label="标准缓存写价（官网参考）">
                                <InputNumber min={0} step={0.00001} style={{ width: "100%" }} placeholder="未填则按输入价" />
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Alert type="info" showIcon title="实际计费基础价留空或 0 时回退标准价；最终用户价 = 实际计费基础价 × 分组倍率。动态档位价优先，之后同样乘分组倍率。" />
                        </Col>
                        <Col span={8}>
                            <Form.Item name="officialInputPrice" label="实际输入价（留空=标准价）">
                                <InputNumber min={0} step={0.00001} style={{ width: "100%" }} placeholder="留空=用标准价" />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="officialOutputPrice" label="实际输出价（留空=标准价）">
                                <InputNumber min={0} step={0.00001} style={{ width: "100%" }} placeholder="留空=用标准价" />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="officialCachePrice" label="实际缓存读价（留空=标准价）">
                                <InputNumber min={0} step={0.00001} style={{ width: "100%" }} placeholder="留空=用标准价" />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="officialCacheWritePrice" label="实际缓存写价（留空=标准价）">
                                <InputNumber min={0} step={0.00001} style={{ width: "100%" }} placeholder="留空=用标准价" />
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Form.Item label="时段定价（可选）" extra="例如 DeepSeek 的高峰 / 空闲价：命中高峰时段按「高峰价」计费，其余时间按「空闲价」；某项价格填 0 表示沿用上面的基础价。时段价优先于动态档位价。">
                                <Flex vertical gap={10}>
                                    <Flex gap={12} align="center" wrap>
                                        <Form.Item name={["timePricing", "enabled"]} valuePropName="checked" style={{ marginBottom: 0 }}>
                                            <Switch checkedChildren="启用" unCheckedChildren="关闭" />
                                        </Form.Item>
                                        <Form.Item name={["timePricing", "weekdays"]} style={{ marginBottom: 0 }}>
                                            <Select mode="multiple" allowClear placeholder="高峰生效星期（留空=每天）" options={weekdayOptions} style={{ minWidth: 260 }} />
                                        </Form.Item>
                                        <Form.Item name={["timePricing", "timezone"]} style={{ marginBottom: 0 }}>
                                            <Input placeholder="时区，默认 Asia/Shanghai" style={{ width: 210 }} />
                                        </Form.Item>
                                    </Flex>
                                    <Form.List name={["timePricing", "peakWindows"]}>
                                        {(fields, { add, remove }) => (
                                            <Flex vertical gap={6}>
                                                {fields.map(({ key, name, ...restField }) => (
                                                    <Flex key={key} gap={8} align="center">
                                                        <Form.Item {...restField} name={[name, "start"]} label="高峰起" style={{ marginBottom: 0 }}>
                                                            <Input placeholder="09:00" style={{ width: 90 }} />
                                                        </Form.Item>
                                                        <Form.Item {...restField} name={[name, "end"]} label="高峰止" style={{ marginBottom: 0 }}>
                                                            <Input placeholder="12:00" style={{ width: 90 }} />
                                                        </Form.Item>
                                                        <Button type="text" danger icon={<MinusCircleOutlined />} onClick={() => remove(name)} />
                                                    </Flex>
                                                ))}
                                                <Button type="dashed" icon={<PlusOutlined />} onClick={() => add({ start: "09:00", end: "12:00" })}>
                                                    添加高峰时段
                                                </Button>
                                            </Flex>
                                        )}
                                    </Form.List>
                                    <Row gutter={8}>
                                        <Col span={12}>
                                            <Typography.Text type="secondary">高峰价（元 / 百万 tokens）</Typography.Text>
                                            <Row gutter={6}>
                                                {timePriceFields.map((field) => (
                                                    <Col span={6} key={`peak-${field.key}`}>
                                                        <Form.Item name={["timePricing", "peak", field.key]} label={field.label} style={{ marginBottom: 0 }}>
                                                            <InputNumber min={0} step={0.00001} style={{ width: "100%" }} />
                                                        </Form.Item>
                                                    </Col>
                                                ))}
                                            </Row>
                                        </Col>
                                        <Col span={12}>
                                            <Typography.Text type="secondary">空闲价（元 / 百万 tokens）</Typography.Text>
                                            <Row gutter={6}>
                                                {timePriceFields.map((field) => (
                                                    <Col span={6} key={`offpeak-${field.key}`}>
                                                        <Form.Item name={["timePricing", "offPeak", field.key]} label={field.label} style={{ marginBottom: 0 }}>
                                                            <InputNumber min={0} step={0.00001} style={{ width: "100%" }} />
                                                        </Form.Item>
                                                    </Col>
                                                ))}
                                            </Row>
                                        </Col>
                                    </Row>
                                </Flex>
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Form.Item label="动态分档定价（可选）" extra="按本次输入 token 长度命中不同档位；档位价格就是实际计费价。最大输入 token 填 0 表示最后一档不限。留空则使用上面的基础显示价。">
                                <Form.List name="tiers">
                                    {(fields, { add, remove }) => (
                                        <Flex vertical gap={8}>
                                            {fields.map(({ key, name, ...restField }) => (
                                                <Flex key={key} gap={6} align="end" wrap>
                                                    <Form.Item {...restField} name={[name, "key"]} label="档位" style={{ marginBottom: 0 }}>
                                                        <Input placeholder="0_272k" style={{ width: 100 }} />
                                                    </Form.Item>
                                                    <Form.Item {...restField} name={[name, "description"]} label="说明" style={{ marginBottom: 0 }}>
                                                        <Input placeholder="≤ 272K" style={{ width: 140 }} />
                                                    </Form.Item>
                                                    <Form.Item {...restField} name={[name, "maxInputTokens"]} label="最大输入 token" style={{ marginBottom: 0 }}>
                                                        <InputNumber min={0} step={1000} style={{ width: 130 }} placeholder="0=不限" />
                                                    </Form.Item>
                                                    <Form.Item {...restField} name={[name, "inputPrice"]} label="输入（计费）" style={{ marginBottom: 0 }}>
                                                        <InputNumber min={0} step={0.00001} style={{ width: 110 }} />
                                                    </Form.Item>
                                                    <Form.Item {...restField} name={[name, "outputPrice"]} label="输出（计费）" style={{ marginBottom: 0 }}>
                                                        <InputNumber min={0} step={0.00001} style={{ width: 110 }} />
                                                    </Form.Item>
                                                    <Form.Item {...restField} name={[name, "cachePrice"]} label="缓存读（计费）" style={{ marginBottom: 0 }}>
                                                        <InputNumber min={0} step={0.00001} style={{ width: 110 }} />
                                                    </Form.Item>
                                                    <Form.Item {...restField} name={[name, "cacheWritePrice"]} label="缓存写（计费）" style={{ marginBottom: 0 }}>
                                                        <InputNumber min={0} step={0.00001} style={{ width: 110 }} />
                                                    </Form.Item>
                                                    <Button type="text" danger icon={<MinusCircleOutlined />} onClick={() => remove(name)} />
                                                </Flex>
                                            ))}
                                            <Button
                                                type="dashed"
                                                icon={<PlusOutlined />}
                                                onClick={() => {
                                                    if (!fields.length) {
                                                        // 第一档默认沿用上面的「显示价」（实际计费价）
                                                        add({
                                                            key: "0_272k",
                                                            description: "完整输入长度 ≤ 272K",
                                                            maxInputTokens: 272000,
                                                            inputPrice: Number(costForm.getFieldValue("officialInputPrice")) || Number(costForm.getFieldValue("inputPrice")) || 0,
                                                            outputPrice: Number(costForm.getFieldValue("officialOutputPrice")) || Number(costForm.getFieldValue("outputPrice")) || 0,
                                                            cachePrice: Number(costForm.getFieldValue("officialCachePrice")) || Number(costForm.getFieldValue("cachePrice")) || 0,
                                                            cacheWritePrice: Number(costForm.getFieldValue("officialCacheWritePrice")) || Number(costForm.getFieldValue("cacheWritePrice")) || 0,
                                                        });
                                                        return;
                                                    }
                                                    const previous = costForm.getFieldValue(["tiers", fields[fields.length - 1].name]) || {};
                                                    const previousMax = Number(previous.maxInputTokens) || 0;
                                                    add({
                                                        key: previousMax > 0 ? `${Math.round(previousMax / 1000)}k_模型上限` : "tier_2",
                                                        description: previousMax > 0 ? `完整输入长度 > ${Math.round(previousMax / 1000)}K` : "",
                                                        maxInputTokens: 0,
                                                        inputPrice: Number(previous.inputPrice) || 0,
                                                        outputPrice: Number(previous.outputPrice) || 0,
                                                        cachePrice: Number(previous.cachePrice) || 0,
                                                        cacheWritePrice: Number(previous.cacheWritePrice) || 0,
                                                    });
                                                }}
                                            >
                                                添加档位
                                            </Button>
                                        </Flex>
                                    )}
                                </Form.List>
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Form.Item name="desc" label="简介">
                                <Input.TextArea rows={3} placeholder="模型简介，会显示在模型广场卡片与详情" />
                            </Form.Item>
                        </Col>
                    </Row>
                </Form>
            </Modal>

            <Modal
                title={groupEditing?.index === null ? "新增调用组" : "编辑调用组"}
                open={Boolean(groupEditing)}
                width={560}
                onCancel={() => setGroupEditing(null)}
                onOk={() => void submitGroup()}
                okText="保存"
                cancelText="取消"
                confirmLoading={isSaving}
                destroyOnHidden
            >
                <Form form={groupForm} layout="vertical" requiredMark={false}>
                    <Row gutter={14}>
                        <Col span={12}>
                            <Form.Item name="id" label="分组 ID" rules={[{ required: true, message: "请输入分组 ID" }]} extra="创建后作为路由与计费标识，请勿随意修改">
                                <Input maxLength={64} placeholder="如 vip" disabled={groupEditing?.index !== null} />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="name" label="名称">
                                <Input maxLength={64} placeholder="如 高级分组" />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="ratio" label="倍率" rules={[{ required: true, message: "请输入倍率" }]}>
                                <InputNumber min={0.0001} step={0.1} style={{ width: "100%" }} />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="desc" label="说明">
                                <Input maxLength={200} placeholder="可选" />
                            </Form.Item>
                        </Col>
                    </Row>
                </Form>
            </Modal>
        </main>
    );
}
