# 能源设计系统 V1.8 · 组件与页面行为清单

> 组件名沿用原站（Element Plus 语义），实现可使用 Svelte 自建组件，但视觉、状态、行为必须等价。
> 每个组件至少覆盖：default / hover / focus / active / disabled / error（适用时）；并具备键盘可达性。

## 1. 布局与滚动
- 页面骨架：前台型（Header 42/56 + 可选 Aside 260 + Main 16 padding + max-width 1320）或中后台型（Header 56 + Aside 208）。
- 容器层级：page → card（白底）→ inset（浅灰子区）→ ghost（虚线占位）；嵌套 ≤3 层。
- Row/Col：24 列；常用 6/8/12/16/18/24；gutter 16（密集 8/紧凑 0/仪表盘 24）。
- Space：9 档 gap；纵向 flex column；换行 flex-wrap；不要用 margin 堆间距。
- Divider：水平/垂直/带文字；实线默认、虚线次要；带文字居中/左/右。
- Scrollbar：极简永显（推荐长内容）；hover 变体仅辅助；必须支持鼠标滚轮、键盘与触控；滚动区域有明确边界（min-height:0）。

## 2. 导航
- 横向顶部 Menu：默认深色文字 / hover、click 主色 / 选中主色 + 2px 下划线；整栏左右 16px；logo 20px 高。
- 纵向 pill Menu：192×40、radius 3、左右 8px 边距；激活 primary.100 背景 + primary.600 文字；三级缩进 12/36/56（最大 60）；容器 <700px 自动折叠 56。
- Tabs：下划线 Line、卡片 Card、边框 Border-card、分段 Segment（40/32）、Pill、可关闭；后台工作区多页签首页固定，关闭激活页签需转移焦点；新建/编辑/复制复用同一编辑器页签。
- Breadcrumb：非末项可点 hover 主色，末项当前不可点 + medium；分隔符 placeholder。
- Steps：等待/进行中/完成/错误四态，横向/纵向；错误提示就近显示。
- PageHeader：返回/分隔符/头像/标题/副标题 + 右侧操作；标题 + 灰色描述；操作使用分段按钮或按钮组。
- Anchor：左侧 2px 主色激活边 + 主色 medium；滚动联动高亮。
- Affix：sticky 实现，不依赖 JS；工具栏/操作条/章节标题/结算条。
- Backtop/Backbottom：scrollTop>200 显示回顶；未到底显示回底；圆形按钮；`data-direction` 切换。

## 3. 按钮与操作
- 五类：主（filled，一页/一模块最多 1）/次（soft）/描边/虚线/文字（权重递减）。
- 六态：default/hover/active/disabled/loading/selected；disabled > loading > selected > active > hover > default。
- 语义色：主按钮与朴素描边支持 success/warning/danger/info；不滥用。
- 形状：默认 radius.md 6px；圆角胶囊；正圆图标；同容器同形状。
- 图标按钮：前缀/后缀/纯图标/文字+图标；纯图标须 aria-label；加载中禁用交互并显示 spinner。
- ButtonGroup：共享 1px 边框，-1px 边缘合并，激活态 z-index 抬升。
- Dropdown：3 个以下操作直接铺开；4 个以上才聚合；Split 分体式；shadow.elevation.2。
- Link：段落/行内弱操作；主色/语义色；默认下划线/悬停/常显/无下划线；Text Button 有 padding，Link 无 padding。
- Splitter：可拖拽；命中区 ≥4px；hover 显示 24×2 把手；primary 色。
- Chip：AI 输入栏/富文本工具栏/过滤器/标签输入；32×32 图标或图标+文字；选中浅蓝底+蓝字，可 × 移除；工具栏唯一主操作用实色。
- 判断准则：先看容器，再用颜色做层级；同容器同形状；跨容器才换形状。

## 4. 输入
- Input：default/hover/focus（主色 border + 外环 rgba(22,93,255,.12)）/active（清除）/filled/loading/success/disabled/error；前缀/字数/前后置文本。
- Textarea：3 行默认；自动增高/字数统计/错误；可拖拽但禁用时禁止 resize。
- InputNumber：± 步进；范围/步长/小数/单位；边界禁用 +；错误在下方。
- Password：显隐切换；强度弱/中/强；禁用隐藏切换。
- Search：前缀图标或后置按钮；清除；无结果提示。
- Select：单选/多选/分组/禁用；面板 elevation.2；选中 primary.100 底 / primary.700 字；多选 Tag；↑↓/Enter/Esc 键盘。
- Autocomplete：历史/推荐；命中高亮；无匹配不展开；异步 loading。
- Cascader：多级联动（列宽 160）；路径以 / 展示；禁用。
- DatePicker / DateTimePicker / TimePicker：日历/时分秒列；今天/选中/禁用；键盘 grid/listbox；校验“必须晚于/早于当前”。
- ColorPicker：预设 + Hex；透明棋盘；取消/确定。
- InputTag：回车/逗号生成；× 或退格删除；上限与重复校验。
- AI Composer：Textarea + Chip + @mention + 主发送；重选功能保留文本；深度思考/联网查询 chip 默认不选中；未激活/激活态用 AI 渐变描边（3px 特例）。

## 5. 选择控件
- Checkbox：default/hover/selected/indeterminate/disabled/disabled-selected；半选由子项推导。
- Radio：单个/横向/纵向/按钮组/卡片；按钮组相邻共享边框、选中 z-index。
- Switch：md 40×20（lg 50×26 / sm 32×16）；带文字/内置文字；异步 loading；危险色仅风险操作。
- Rate：半星、辅助文字、颜色分级、只读、三尺寸。
- Slider：单/区间/离散/输入联动/禁用；tab/键盘可操作。
- Transfer：两列对调；搜索；禁用项不可移动。

## 6. 反馈与弹层（决策树）
- A 系统主动：Toast（临时，3s，顶部居中，单行）、Notification（4.5s，角落，标题+描述）、Alert（常驻 inline，可关闭，4 语义色 + 操作链接）。
- B 用户主动：Tooltip（hover，只读，12 方位，深色默认/浅色长文）、Popover（click，富内容 ≤3–4 行，可按钮）、Popconfirm（一句话确认；不可逆红色确认，可逆主色）。
- C 状态指示：区域 Loading（absolute 覆盖 + 不可交互） vs 全屏 Loading（fixed 视口 + blur）；<300ms 不加。
- D 模态：Dialog（sm 360/md 480/lg 720；body 超 60vh 内部滚动；焦点陷阱；ESC/遮罩关闭可配置）、MessageBox（alert/confirm/prompt/error）、Drawer（4 方向；右侧 400 最常用；蒙层按场景决定）、Tour（遮罩挖孔/进度/跳过/完成）。
- 不使用蒙层的场景：Tooltip/Popover/Popconfirm/Toast/Notification/辅助属性 Drawer/工具调色板。
- 禁止：禁 ESC + 禁蒙层关闭 + 隐藏关闭按钮；给 Tooltip/Popover 加蒙层；Drawer 透明蒙层；Dialog 内再套滚动列表。

## 7. 数据展示
- Table：表头/hover/斑马/选中/排序/行选择/左右固定列/筛选/截断 Tooltip/展开行/空态；操作链接统一主色；多操作用灰竖线分隔；状态点 8px 语义色；空态保留表头 + 插画 + 文案；分页共用 1px 边框；关闭标签/关闭行需确认。
- Tag：语义色填充/Plain/可关闭/三尺寸/圆角；状态点；文字简洁。
- Badge：数字/红点/自定义色；>99 用 99+；白描边。
- Avatar：xs20/sm24/md32/lg48/xl64；文字取姓首字/英文首字母；头像组重叠 10px + 2px 白边。
- Card：基础/带头操作/带封面/hover 抬升；封面可用 AI 渐变装饰。
- Descriptions：键值对；基础/边框；label 灰底。
- Statistic：标题+数值+前后缀+趋势（涨绿跌红）。
- Progress：线性/圆环；语义色；三尺寸。
- Tree：展开/收起；checkbox 父子联动半选。
- Collapse：多开/手风琴；FAQ/设置分组。
- Timeline：实心完成/主色当前/空心未来；竖线末尾透明。
- Calendar：月视图；今日/选中/事件 chip。
- Pagination：总数/每页条数/页码/跳转；边界禁用。
- Image：占位/失败/真实图；圆角/圆形头像。
- Skeleton：文本/列表/卡片；1.4s 闪光。
- Empty：404/数据异常/无权限/网络异常/维护/暂无数据；插画+文案+行动。
- Result：成功/失败/警告/信息；大反馈；图标外圆 64、SVG 36；操作按钮。
- Carousel：基础/外置指示器/卡片化；自动 4s（3–5s）；hover 暂停。

## 8. 文件与媒体
- Upload：按钮/拖拽（solid/dashed）；文件类型图标 32px；文件行 4 状态（处理中 spinner、已上传绿色徽标、上传中进度、失败红色徽标）；失败原因具体；行内白底描边、浮层阴影；表格列表/浮层状态栏；前置校验。
- Image Upload：100×100 卡片；默认/禁用/悬浮/上传中/失败/成功/hover；失败卡红色破损+× 常显；成功 hover 放大 1.15+×；多图 wrap；上限 9 张/20M。
- Watermark：文字/多行/密集/Logo；opacity 0.08–0.18，rotate -22~-30，gap 120×80/180×120，font 12/14，z-index 1 且 pointer-events:none；用于报告/敏感数据/导出，不用于登录/普通工作台。
- Image Viewer：缩略 120×120；全屏黑色 0.85 遮罩；缩放/旋转/翻页/下载/ESC/←→。
- Video：max 720/480/320；16:9；5 控件（播放/进度/时间/音量/全屏）；悬浮控制栏淡出；键盘。
- Audio：卡片 + 可最小化浮窗；封面即播放；跑马灯/光晕；卡片进度/时间；浮窗可拖动、关闭重置；同时只播一个。

## 9. AI Chat 组件
- Mode Preview：思考模式/Agent模式；用户消息气泡（时间/复制/编辑）、思考/检索/引用/最终回答/反馈（赞踩/收藏/复制/重新生成）。
- 思考状态：正在思考/折叠/完成态；检索摘要与引用可展开核查；默认收敛，用户可展开。
- AI 输入框：见 Input 第 13 节；失败/降级需明示；AI 不参与确定性数值写回。
- 用户/AI 消息：角色区分、来源引用、流式正文、操作栏；禁止 `{@html}` 未清洗渲染。

## 10. 图标
- 24×24/2px；继承 currentColor；按钮/输入 20px，表格 16px，导航 20–24，空状态 32+；纯图标按钮 aria-label；不在代码中手绘近似图标；使用 Tabler/IconPark 或本地离线 SVG。

## 11. V1.8.1 落地修订（强制）

- **InputNumber**：必须有 `−`/`＋` 按钮（40/32 高），边界禁用、键盘 ↑↓、步长/小数、单位后缀；不得退化为普通 text input。
- **Select/Dropdown**：自定义浮层+`shadow.elevation.2`，选中主色，支持禁用/多选 Tag/键盘；不得使用浏览器默认下拉。
- **Table**：表头浅底、1px 边框、行 hover/选中、操作链接主色、状态点、分页与表格共用边框；不得使用浏览器默认表格。
- **Button**：一屏/模块最多 1 个主按钮；高度/圆角/状态统一；同容器同形状。
- **数值单位**：数值输入的单位必须在输入框之后（后缀或紧邻右侧单位），不能只放在 hint；范围/说明另起一行用 tertiary 色。
- **字体层级**：页面标题 24/600、区块 18/600、卡片 16/600、正文 14/400、标签 12/500、说明 12/400；标题/正文用字号+字重+间距区分。
- **辅助文字**：`text.tertiary #5A6270`；`placeholder #6F7683` 仅占位，不得作说明；说明文字对比度 ≥4.5:1。
- **导航**：取消"规范与口径/指南/帮助"一级页面；上下文引导由页面内说明/编制助手承载。
- **编制助手（AgentKit）**：右下角 FAB（right22/bottom70, 44 高, 圆角24, 主色, elevation3）+ 344px 卡片；状态摘要、block/warn/pass 建议、goto/fix 动作、上下文/版本；ESC/外部点击关闭、打印隐藏；纯 UI 旁路不改数值、不伪造动作。
- **滚动/报告**：保留现有报告版式例外；助手/表格/下拉/卡片不得造成外层 overflow 截断。

### V1.8.1 补充：AgentKit 状态条与遗留入口
- AgentKit 固定包含底部状态条（26px、白底、上边框、井号/样点/曲线/有效层/净厚/交付），打印隐藏；助手打开/关闭不改变状态条。
- 取消指南/规范页后不得残留“口径/规范速查”按钮或旧入口；动作/建议执行后必须同步重算并刷新助手数据。

## 12. V1.8.2 全局缺陷修订（强制）

- **正文 14px**：表格单元格/表单值/状态行/卡片描述/列表项/弹窗正文统一 14/22；12px 仅 Tag/Caption/辅助说明，不得用于正文。
- **卡片间距**：容器 gap 为 16（页面区块）/12（卡片组）；子卡片不得叠加 margin；System 页无例外；卡片 radius 8px（大容器 12px），渐变装饰不得用 border-image 破坏圆角。
- **滚动**：主区/面板/抽屉/弹窗内容底部留白 ≥24px（32 推荐）；最后内容完整可见；禁止双滚动与底栏遮挡；验收以滚到底最后内容块可见为准。
- **InputNumber**：固定 `[−][右对齐数值][单位][＋]`；数值右对齐+tabular；单位不覆盖数值；标签左对齐；单位/提示/错误独立行。
- **按钮顺序**：同组主按钮（实色）在前，次按钮（描边/浅色）在后，文字按钮最后；主按钮唯一；纵向同序。
- **版心**：WLE 四屏统一 `screen-inner` 最大宽 1320、左右 padding 16–24、底部 32；C 屏不得单独缩窄/加宽。

## 13. V1.8.3 滚动容器防压缩（强制）

- 纵向 flex 滚动容器 `.panel-scroll` / `.ds-drawer-body` / 助手 body 的直接子项 `flex:0 0 auto`；`.ds-collapse` 禁止 flex-shrink；卡片内容不得被父级 `overflow:hidden` 截断。
- 验收：所有折叠卡/内容卡 `clientHeight >= scrollHeight`；父容器可滚到最后一项；移动端/窄屏同样不裁切。

## 14. V1.8.4 业务细节修订（强制）

- **Word 导出**：封面独立一页、目录另起一页；图/图表超 A4 宽时等比缩放宽度，不裁剪、不拉伸。
- **InputNumber**：C 屏基础信息/数据源数值必须右对齐；隐藏原生 number spinner（与 `−/＋` 重复）；保留自定义控制与单位布局。
- **AI 复核配置卡**：去掉顶部渐变线；保持 8px 圆角，禁用 border-image。
- **交付校验表**：V1—V4 首列与第二列同字号，首列仅加粗；不得放大字号/改变行高。
- **Toolbar**：成果库/系统状态右上角均为“刷新（左）→ 返回工作台（右）”，返回工作台与刷新同款次按钮；刷新 loading 固定宽度，不撑开、标题不位移。
- **Logo**：WLE 官方资产、固定尺寸/圆角/间距、不拉伸、不叠加多余装饰；桌面 36、窄屏 32，垂直居中。
