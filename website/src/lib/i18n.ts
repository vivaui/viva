import type { Nav, Page, Section } from './types';
import { withBase } from './base.ts';

export const locales = ['zh', 'en'] as const;
export type Locale = typeof locales[number];
export const defaultLocale: Locale = 'zh';
export const languageNames = { zh: '简体中文', en: 'English' };

export function isLocale(value: unknown): value is Locale {
  return value === 'zh' || value === 'en';
}

export function componentsPath(locale: Locale): string {
  return withBase(`/${locale}/components/`);
}

export function componentPath(locale: Locale, component?: string): string {
  return component ? withBase(`/${locale}/ui/${component}/`) : componentsPath(locale);
}

export function languagePath(locale: Locale, currentID: string): string {
  return currentID === 'components' ? componentsPath(locale) : componentPath(locale, currentID);
}

const english = {
  skip: 'Skip to content', home: 'Viva documentation home',
  components: 'Components', componentsSummary: 'Every component in the library, grouped by category.',
  language: 'Documentation language', darkTheme: 'Dark theme', light: 'Light', dark: 'Dark',
  browse: 'Browse components', search: 'Search components', searchPlaceholder: 'Search…',
  noMatches: 'No matching components. Try another name or category.', matches: 'matching components',
  preview: 'Preview', copySource: 'Copy source',
  exampleUsage: 'Usage', copyUsage: 'Copy usage',
  pageApi: 'Page API', componentSource: 'Component source', pageApiSource: 'Page API source', exampleSource: 'Example source',
  canvasRecipe: 'Canvas recipe: use it inside ui.Control/Draw, or use the ui.* page control where one exists.',
  copyInstall: 'Copy install command', copyCode: 'Copy code', copying: 'Copying…', copied: 'Copied',
  copiedNotice: 'Copied to clipboard.', copyFailed: 'Copy failed. Select the text and press Ctrl+C or ⌘C.',
  reset: 'Reset', resetExample: 'Reset this example', openPreview: 'Open preview', retry: 'Retry preview',
  starting: 'Starting Go WebAssembly…', waiting: 'Preview loads as you scroll into view.',
  noJS: 'Enable JavaScript to run the preview. Go source and install commands remain available.',
  unavailable: 'Preview unavailable',
  timeout: 'The runtime did not respond within 60 seconds. Retry the preview.',
  runtimeError: 'The Go runtime reported an error:',
  installation: 'Installation', installHint: 'Copy the recipe into your own project.', installUnavailable: 'The installer does not package this recipe yet. Use the source link above and keep its package dependencies together.',
  installCommand: 'Install command', repositoryCommand: 'Repository command',
  viewSource: 'View source',
  versions: 'Documentation version',
  previewSize: 'Size', previewOptions: 'Options', previewDisabled: 'Disabled', previewLoading: 'Loading',
  toc: 'On this page', keyboard: 'Keyboard', keyboardIntro: 'Use Tab to move between controls and Ctrl/⌘ K to search the catalog. Inside a preview, the Go runtime handles keyboard input.',
};

const chinese: typeof english = {
  skip: '跳转到正文', home: 'Viva 文档首页',
  components: '组件', componentsSummary: '组件库的全部组件，按类别分组。',
  language: '文档语言', darkTheme: '深色主题', light: '浅色', dark: '深色',
  browse: '浏览组件', search: '搜索组件', searchPlaceholder: '搜索组件…',
  noMatches: '没有匹配的组件，试试名称或分类。', matches: '个匹配组件',
  preview: '预览', copySource: '复制源码',
  exampleUsage: '用法', copyUsage: '复制用法',
  pageApi: '页面 API', componentSource: '组件源码', pageApiSource: '页面 API 源码', exampleSource: '示例源码',
  canvasRecipe: '画布 recipe：在 ui.Control/Draw 内使用；有页面控件时优先用 ui.*。',
  copyInstall: '复制安装命令', copyCode: '复制代码', copying: '复制中…', copied: '已复制',
  copiedNotice: '已复制到剪贴板。', copyFailed: '复制失败，请选中文本后按 Ctrl+C 或 ⌘C。',
  reset: '重置', resetExample: '重置此示例', openPreview: '单独打开', retry: '重试预览',
  starting: '正在启动 Go WebAssembly…', waiting: '滚动到此处时加载预览。',
  noJS: '启用 JavaScript 后可运行预览；源码和安装命令仍可直接查看。',
  unavailable: '预览暂不可用',
  timeout: '运行时在 60 秒内未响应，请重试预览。',
  runtimeError: 'Go 运行时报错：',
  installation: '安装', installHint: '将组件源码复制到自己的项目，直接修改。', installUnavailable: '安装器尚未打包此配方。请使用标题旁的源码链接，并一并保留它依赖的同包组件。',
  installCommand: '安装命令', repositoryCommand: '仓库命令',
  viewSource: '查看源码',
  versions: '文档版本',
  previewSize: '尺寸', previewOptions: '选项', previewDisabled: '禁用', previewLoading: '加载中',
  toc: '本页内容', keyboard: '键盘操作', keyboardIntro: 'Tab 在控件间移动；Ctrl/⌘ K 搜索组件。进入预览后，键盘事件由 Go 运行时处理。',
};

export const messages = { zh: chinese, en: english };
// Order drives the component index. Map insertion order preserves it; a
// category without a translation fails categoryLabel instead of disappearing.
const categories: Record<string, string> = {
  Basic: '基础', Layout: '布局', Navigation: '导航', Forms: '表单',
  'Data Display': '数据展示', Feedback: '反馈', Overlays: '浮层',
};
// Releases up to v0.7.1 grouped their catalog otherwise, and this shell builds
// their pages too (tools/build-website-versions). Keep a category here for as
// long as a documented release has it.
const releasedCategories: Record<string, string> = {
  Actions: '操作', Communication: '沟通', Data: '数据', 'Date & Time': '日期与时间',
  Disclosure: '展开收起', Display: '展示', Media: '媒体', Overlay: '浮层',
};
const categoryLabels: Record<string, string> = { ...categories, ...releasedCategories };
const categoryOrder = Object.keys(categoryLabels);
export function categoryLabel(locale: Locale, value: string): string {
  if (!categoryLabels[value]) throw new Error(`Missing category translation: ${value}`);
  return locale === 'zh' ? categoryLabels[value] : value;
}

export function componentGroups<T extends Nav>(pages: T[], locale: Locale): { Category: string; Label: string; Pages: T[] }[] {
  const groups = new Map<string, T[]>();
  for (const page of pages) {
    const entries = groups.get(page.Category) ?? [];
    entries.push(page);
    groups.set(page.Category, entries);
  }
  return [...groups.entries()]
    .map(([Category, entries]) => ({
      Category,
      Label: categoryLabel(locale, Category),
      Pages: entries.sort((left, right) => left.Title.localeCompare(right.Title, 'en')),
    }))
    .sort((left, right) => categoryOrder.indexOf(left.Category) - categoryOrder.indexOf(right.Category));
}

const chineseComponentNames: Record<string, string> = {
  button: '按钮',
  'button-group': '按钮组',
  toggle: '切换按钮',
  'toggle-group': '切换按钮组',
  bubble: '气泡',
  message: '消息',
  'message-scroller': '消息滚动',
  table: '表格',
  tree: '树',
  'tree-navigation': '树形键盘导航',
  attachment: '附件',
  avatar: '头像',
  carousel: '走马灯',
  chart: '图表',
  'metric-card': '指标卡',
  calendar: '日历',
  accordion: '手风琴',
  collapsible: '折叠面板',
  badge: '徽章',
  item: '列表项',
  kbd: '键帽',
  markdown: 'Markdown 文本',
  marker: '标记',
  typography: '排版',
  alert: '警告',
  empty: '空状态',
  progress: '进度条',
  skeleton: '骨架屏',
  sonner: '堆叠通知',
  spinner: '加载中',
  toast: '轻提示',
  checkbox: '复选框',
  combobox: '组合框',
  field: '表单字段',
  form: '表单',
  input: '输入框',
  'input-group': '输入框组',
  'input-otp': '验证码输入',
  label: '标签',
  'native-select': '原生选择器',
  questionnaire: '问卷',
  'radio-group': '单选组',
  'segmented-control': '分段控制器',
  select: '选择器',
  slider: '滑块',
  switch: '开关',
  textarea: '多行输入',
  'aspect-ratio': '宽高比',
  card: '卡片',
  dock: '面板停靠',
  resizable: '可调整大小',
  'scroll-area': '滚动区域',
  separator: '分隔线',
  breadcrumb: '面包屑',
  menubar: '菜单栏',
  'navigation-menu': '导航菜单',
  pagination: '分页',
  sidebar: '侧边栏',
  tabs: '标签页',
  'alert-dialog': '警告对话框',
  popover: '弹出框',
  sheet: '侧边面板',
  tooltip: '工具提示',
  command: '命令面板',
  'context-menu': '上下文菜单',
  dialog: '对话框',
  drawer: '抽屉',
  'dropdown-menu': '下拉菜单',
  'hover-card': '悬停卡片',
  'code-diff': '代码差异',
  'code-editor': '代码编辑器',
  'code-merge': '三方合并',
  'color-picker': '颜色选择器',
  'color-swatch': '颜色色块',
  'multi-select': '多选',
  'single-select': '单选',
  'avatar-editor': '头像编辑器',
  'image-view': '图片视图',
  graph: '关系图谱',
  'column-resize': '列宽调整',
  'reorder-grid': '排序网格',
  'reorder-list': '排序列表',
  'icon-hover': '图标悬停',
  'chart-area': '面积图',
  'chart-bar': '柱状图',
  'chart-downsample': '图表降采样',
  'split-button': '分离按钮',
  list: '列表',
  descriptions: '描述列表',
  tag: '标签',
  timeline: '时间轴',
  'expandable-text': '可展开文本',
  'progress-ring': '环形进度',
  result: '结果页',
  'date-picker': '日期选择器',
  'input-number': '数字输入框',
  rate: '评分',
  'select-groups': '分组选择',
  'slider-marks': '滑块刻度',
  'time-picker': '时间选择器',
  transfer: '穿梭框',
  upload: '文件上传',
  anchor: '锚点',
  comment: '评论',
  'image-preview': '图片预览',
  mentions: '提及',
  tour: '引导',
  'overflow-list': '折叠列表',
  statistic: '统计数值',
  'input-tag': '标签输入',
  autocomplete: '自动补全',
  indicator: '角标',
  'labeled-divider': '带文字分隔线',
  'editable-tabs': '可编辑标签页',
  steps: '步骤条',
  popconfirm: '气泡确认框',
};

export function componentName(locale: Locale, id: string, fallback: string): string {
  return locale === 'zh' ? chineseComponentNames[id] ?? fallback : fallback;
}

export function componentLabel(locale: Locale, id: string, fallback: string): string {
  const name = componentName(locale, id, fallback);
  return locale === 'zh' && name !== fallback ? `${fallback} ${name}` : fallback;
}

const englishComponents: Record<string, { summary: string; examples: Record<string, [string, string]> }> = {
  list: { summary: 'A virtualized page list with multi-selection, pinned section headings, drag-to-reorder rows and sideways scrolling.', examples: {
    overview: ['Overview', 'The file list with selection, pinned groups and reordering.'],
    selection: ['File list', 'Icons, names, sizes and dates lie side by side; the heading of the section at the top stays there, and the list itself handles the selection and the drag.'],
  } },
  'tree-navigation': { summary: 'Keyboard navigation for a tree whose visible rows and expansion state are owned by the application.', examples: {
    overview: ['Overview', 'Moving, expanding and collapsing with the arrow keys.'],
    default: ['Keyboard navigation', 'Focus Production. Press Right Arrow to expand it or move to its first child, and Left Arrow to return to its parent or collapse it.'],
  } },
  'button-group': { summary: 'Related actions that share one border, horizontally or vertically.', examples: {
    overview: ['Overview', 'Horizontal, vertical, disabled and mixed-variant groups in one window.'],
  } },
  select: { summary: 'A native menu whose value and open state belong to the application.', examples: {
    overview: ['Overview', 'Choosing a value, the required one and the disabled one in one window.'],
  } },
  'radio-group': { summary: 'A single choice the caller keeps, laid out vertically or horizontally.', examples: {
    overview: ['Overview', 'Vertical, horizontal, invalid and disabled groups in one window.'],
  } },
  'toggle-group': { summary: 'Stable groups with single or multiple selection.', examples: {
    overview: ['Overview', 'Single, multiple and vertical disabled groups in one window.'],
  } },
  toggle: { summary: 'Compact two-state actions whose active bits the caller keeps.', examples: {
    overview: ['Overview', 'Format bits, sizes, validation and disabled states in one window.'],
  } },
  'icon-hover': { summary: 'A gesture played once after a dwell, without moving layout or hits.', examples: {
    overview: ['Overview', 'The glyph lifts and settles after the pointer rests on it.'],
  } },
  button: { summary: 'Button variants, modifiers, sizes, icons, loading and disabled states.', examples: {
    overview: ['Overview', 'Every variant, modifier, icon, size, loading and disabled state in one window.'],
    default: ['Click counter', 'Click or use the keyboard to update an application-owned counter.'],
    variants: ['Variants', "Pick a variant by the action's priority; semantic colors carry the outcome, not emphasis."],
    modifiers: ['Modifiers', "Outline keeps the variant's color on a rim and Text drops the surface; both combine with any variant."],
    sizes: ['Sizes', 'XSmall, Small, Medium and Large; leaving the size unset uses Medium.'],
    icons: ['Icons', 'An icon can lead a label or stand alone through IconOnly.'],
    loading: ['Loading', "Loading replaces the icon with a spinner and keeps the button's width and hit area."],
    disabled: ['Disabled', 'A disabled button keeps its label and accessibility semantics, is skipped by Tab and cannot activate.'],
  } },
  marker: { summary: 'Marker', examples: {
    default: ['Default', 'The usual icon and label marker.'],
    variants: ['Variants', 'Separator and border forms.'],
    progress: ['Progress', 'The spinner marks work in progress.'],
    overview: ['Overview', 'Metadata, the three forms and the progress marker in one window.'],
  } },
  markdown: { summary: 'Markdown', examples: {
    answer: ['Answer', 'Headings, lists, quotes and links.'],
    blocks: ['Blocks', 'Fenced code and a table.'],
    unclosed: ['Unclosed', 'An unfinished stream keeps its markers.'],
    overview: ['Overview', 'The answer, the blocks and the unfinished stream in one window.'],
  } },
  item: { summary: 'Interactive list rows with density and surface variants.', examples: {
    overview: ['Overview', 'The selectable row, the surfaces and the disabled row in one window.'],
    default: ['Selectable row', 'Clicking the row flips the line the caller keeps.'],
    variants: ['Surface and density', 'Outline, muted and disabled rows in three densities.'],
  } },
  'metric-card': { summary: 'A dashboard card with a title, a value and a trend.', examples: {
    overview: ['Overview', 'The single metric and the trend pair in one window.'],
    default: ['Single metric', 'The value, the trend, the period and the icon.'],
    trends: ['Trend comparison', 'An improving trend beside a regressing one.'],
  } },
  'chart-bar': { summary: 'Grouped and stacked bars that share the area chart’s axes and hover model.', examples: {
    overview: ['Overview', 'Grouped and stacked bars in one window.'],
    default: ['Grouped bars', 'One bar per series, side by side.'],
    stacked: ['Stacked bars', 'The series sum into one column per category.'],
  } },
  'chart-downsample': { summary: 'Reduce a hundred thousand points to the pixel budget before drawing.', examples: {
    overview: ['Overview', 'The reduced CPU history curve.'],
    default: ['Largest-triangle reduction', 'Keep the bucket edges and the prominent points.'],
  } },
  'chart-area': { summary: 'Areas and lines from typed slices, with axes, grid, stacking and hover.', examples: {
    overview: ['Overview', 'Gradient, line, step, stacked and percent-stacked areas in one window.'],
    'area-style': ['Custom gradient', 'Fill opacity and gradient endpoints per series.'],
    default: ['Gradient area', 'One series, a smooth curve fading from its colour.'],
    linear: ['Line and dots', 'No fill, a dot per point and a grid on both axes.'],
    step: ['Step curve', 'Each value holds until the next midpoint.'],
    stacked: ['Stacked', 'Series sum from the bottom up; the axis follows the total.'],
    expanded: ['Percent stacked', 'Every x normalises to 100%.'],
    interactive: ['Hover and keyboard', 'Pointer or arrow keys move the hovered point; the tooltip flips at the edges.'],
  } },
  'carousel': { summary: 'A clipped viewport whose index and offset the application owns.', examples: {
    overview: ['Overview', 'The horizontal and vertical carousels in one window.'],
    horizontal: ['Horizontal carousel', 'Previous and next change the caller index.'],
    vertical: ['Vertical carousel', 'The same geometry on a vertical axis.'],
  } },
  'calendar': { summary: 'A calendar whose month snapshots and selection the app owns: one or more months, the months of a year, or a page of years.', examples: {
    overview: ['Overview', 'The single-day, the range, the blocked dates and the two-month calendar in one window.'],
    month: ['Single day', 'Month navigation, today and the chosen day; press the month or the year for its view and choose from it.'],
    views: ['Month and year views', 'Twenty years to a page; press the month for the twelve of that year. A choice returns to its days.'],
    range: ['Date range', 'Click two days in turn: solid ends joined by a band.'],
    disabled: ['Disabled dates', 'Weekends and the 22nd to the 26th cannot be chosen: no hover, no click, and the arrows step over them.'],
    multiple: ['Multiple months', 'Two months side by side under one navigation, each captioned with its month and year; a choice can cross them.'],
    sizes: ['Sizes', 'Small, Default and Large: the cells and their labels scale together.'],
  } },
  attachment: { summary: 'File and image attachments with size, orientation and transfer states.', examples: {
    overview: ['Overview', 'Transfer states, sizes and the action group in one window.'],
    default: ['Transfer states', 'Click the attachment to walk through complete, uploading, processing and failed.'],
    variants: ['Sizes and orientation', 'A small file beside a vertical image cover.'],
    actions: ['Actions and groups', 'Remove and retry actions, and a row of attachments.'],
  } },
  tree: { summary: 'A compact tree whose flat rows, expansion and selection the application owns.', examples: {
    overview: ['Overview', 'Expandable, selectable and disabled trees in one window.'],
    default: ['Host directory', 'Group disclosure and leaf content use separate stable ids.'],
    selection: ['Selection', 'Clicking a host row flips the caller current item.'],
    disabled: ['Disabled branch', 'The hierarchy stays, but no group opens and no row is chosen.'],
  } },
  graph: { summary: 'A backlink graph the application simulates, with hover, drag, pan and zoom.', examples: {
    overview: ['Overview', 'Switch between the vault and the local neighborhood in one window.'],
    vault: ['Vault', 'The whole vault in one force simulation.'],
    local: ['Local neighborhood', 'The two-hop neighborhood of the current note.'],
  } },
  table: { summary: 'A compact, selectable native data table.', examples: {
    overview: ['Overview', 'Default, selection, alignment, checked, filter and overflow behind one toggle row.'],
    default: ['Bills', 'Header, three rows, a footer and a caption.'],
    selection: ['Selection', 'Clicking a stable row id flips the caller selection bit.'],
    alignment: ['Alignment', 'Three columns aligned left, center and right.'],
    checked: ['Checkboxes', 'Selection with a checkbox column; the header selects all.'],
    filter: ['Column filter', 'A funnel button on the header reports which column was pressed.'],
    overflow: ['Overflow', 'A narrow cell ends with an ellipsis; FitHeadings grows it to the heading.'],
  } },
  'progress': { summary: 'A determinate progress bar that clamps its boundaries.', examples: {
    overview: ['Overview', 'Determinate progress and the queued/running/complete states in one window.'],
    default: ['Upload progress', 'One caller-owned determinate value.'],
    states: ['States', 'Empty, running and complete together.'],
  } },
  'separator': { summary: 'Horizontal and vertical rules that group content.', examples: {
    overview: ['Overview', 'Horizontal and vertical rules in one window.'],
    horizontal: ['Horizontal groups', 'A one-pixel rule between settings rows.'],
    vertical: ['Vertical groups', 'A rule between compact metrics.'],
  } },
  'spinner': { summary: 'A light loading indicator whose phase the caller advances.', examples: {
    overview: ['Overview', 'The loading row, all eight phases and the constrained sizes in one window.'],
    default: ['Loading', 'One static phase beside the status text.'],
    phases: ['Phases', 'All eight frames, chosen by the caller.'],
    sizes: ['Sizes', 'The 16px glyph centred in 16, 32 and 48px bounds.'],
  } },
  'skeleton': { summary: 'A static loading placeholder with no timer behind it.', examples: {
    overview: ['Overview', 'The content placeholder, the profile card and the opacity rows in one window.'],
    default: ['Content placeholder', 'A title block and three body lines.'],
    profile: ['Profile card', 'A circle avatar with name and handle lines.'],
    opacity: ['Explicit opacity', 'Four lines at different static opacities.'],
  } },
  'aspect-ratio': { summary: 'A stable content ratio across container widths.', examples: {
    overview: ['Overview', 'The 16:9 preview and the 1:1 cover in one window.'],
    default: ['16:9 preview', 'The box derives height from the width the layout gives it.'],
    square: ['Square cover', 'The same API with a 1:1 ratio.'],
  } },
  'label': { summary: 'A field label with a required mark and a disabled state; clicking it focuses its control.', examples: {
    overview: ['Overview', 'The field label and the three label states in one window.'],
    default: ['Field label', 'The label focuses its field when clicked.'],
    states: ['Label states', 'Normal, required and disabled labels.'],
  } },
  'collapsible': { summary: 'A single disclosure panel that expands to show its content.', examples: {
    overview: ['Overview', 'The expandable and the disabled panel in one window.'],
    default: ['Build output', 'The header toggles the caller state.'],
    disabled: ['Disabled', 'A panel that never opens.'],
  } },
  accordion: { summary: 'Several disclosure sections whose open state the caller keeps.', examples: {
    overview: ['Overview', 'The FAQ, the disabled list and the five panel looks behind one toggle row.'],
    default: ['FAQ', 'Each header toggles independently.'],
    disabled: ['Disabled', 'Content stays, but no header opens.'],
    panel: ['Panel', 'A bordered panel with a disclosure triangle and tinted content.'],
    'panel-borderless': ['Borderless', 'No frame and no radius.'],
    'panel-nested': ['Nested panel', 'A panel inside the content of another.'],
    'panel-icon-right': ['Icon right', 'The triangle sits at the end of the header row.'],
    'panel-no-icon': ['No icon', 'A header without its triangle.'],
  } },
  tooltip: { summary: 'A synchronous overlay whose open policy and delay the caller owns.', examples: {
    overview: ['Overview', 'The hover tip, the four sides and the clamped trigger in one window.'],
    default: ['Hover tip','Hovering or clicking the trigger opens the tip above it.'],
    sides: ['Four sides','Top, right, bottom and left in one window.'],
    clamped: ['Viewport clamping','An edge trigger keeps its tip inside the window.'],
  } },
  'segmented-control': { summary: 'A compact switch with stable option order and a caller-owned single choice.', examples: {
    overview: ['Overview', 'The plain control, the disabled option and the disabled control in one window.'],
    default: ['View mode', 'Switch between list, board and timeline.'],
    states: ['Disabled options', 'An unavailable option and a fully disabled control.'],
  } },
  'native-select': { summary: 'A select trigger whose popup lifecycle the operating system owns.', examples: {
    overview: ['Overview', 'The system popup and the compact, invalid and disabled states in one window.'],
    default: ['System popup', 'The platform adapter owns the popup.'],
    states: ['Trigger states', 'Compact, invalid and disabled triggers.'],
  } },
  'input-otp': { summary: 'Grouped verification-code slots with selection, composition and a caret snapshot.', examples: {
    overview: ['Overview', 'The six-digit code and the state snapshot behind one toggle row.'],
    default: ['Six digits', 'Type to advance, backspace to delete.'],
    states: ['Code states', 'Selection, IME composition and the invalid state.'],
  } },
  'single-select': { summary: 'A page select with a caller-owned value, optional creation and a disabled form.', examples: {
    overview: ['Overview', 'The select with create and the disabled select in one window.'],
    default: ['Select and create', 'Choose an entry or type a new name.'],
    disabled: ['Disabled', 'Keeps its value and refuses edits.'],
  } },
  'color-swatch': { summary: 'A row of colour choices with a selected ring and a disabled option.', examples: {
    overview: ['Overview', 'The palette with a disabled option.'],
    palette: ['Palette', 'Choose a colour from the row; the page keeps the value.'],
  } },
  'reorder-list': { summary: 'A list the reader reorders by dragging a handle, or with the keyboard.', examples: {
    overview: ['Overview', 'The reorderable list.'],
    default: ['Reorder entries', 'The handle starts the drag; arrows move it too.'],
  } },
  'dock': { summary: 'A docked layout: side panel, main area and bottom strip in one frame.', examples: {
    overview: ['Overview', 'The docked panes.'],
    default: ['Dock layout', 'Panels share the frame with explicit widths.'],
  } },
  'reorder-grid': { summary: 'A card grid the reader reorders by dragging, or with the keyboard.', examples: {
    overview: ['Overview', 'The draggable card grid.'],
    default: ['Host order', 'Dragging a card swaps it with its target.'],
  } },
  'bubble': { summary: 'Chat messages from either side, with variants and a reaction line.', examples: {
    overview: ['Overview', 'The conversation and the variant bubbles in one window.'],
    default: ['Project discussion', 'Messages from both sides with a reaction line.'],
    variants: ['Variants', 'Secondary, outline and destructive bubbles.'],
  } },
  'image-view': { summary: 'A decoded bitmap fitted to its viewport, shown at actual pixels, or zoomed and panned.', examples: {
    overview: ['Overview', 'Fit, actual pixels and the zoomed view in one window.'],
    fit: ['Fit preview', 'The whole image centred in the viewport.'],
    actual: ['Actual pixels', 'One bitmap pixel per device pixel.'],
    'zoom-pan': ['Zoom and pan', 'The page owns zoom and pan; the view clips.'],
  } },
  'message': { summary: 'A message row with avatar, metadata and a composable body slot.', examples: {
    overview: ['Overview', 'Incoming, both directions and consecutive messages in one window.'],
    default: ['Incoming message', 'Avatar, name, time, body and actions.'],
    alignment: ['Both directions', 'End mirrors the row to the other side.'],
    group: ['Consecutive messages', 'Repeated rows reserve the avatar column.'],
  } },
  'resizable': { summary: 'A splitter that returns the exact panel geometry for horizontal and vertical layouts.', examples: {
    overview: ['Overview', 'Horizontal, vertical and disabled splitters behind one toggle row.'],
    horizontal: ['Horizontal split', 'Drag the handle to move the boundary.'],
    vertical: ['Vertical split', 'The same splitter in a column.'],
    disabled: ['Disabled splitter', 'Geometry stays, interaction goes.'],
  } },
  'scroll-area': { summary: 'Clipped content with native scrollbar geometry and a caller-owned offset.', examples: {
    overview: ['Overview', 'Vertical and two-axis scrolling behind one toggle row.'],
    vertical: ['Vertical content', 'Scrolling updates the caller offset.'],
    'both-axes': ['Two-axis content', 'Horizontal and vertical offsets and corners.'],
  } },
  'field': { summary: 'A structured field: label, description, error and a slot for the caller control.', examples: {
    overview: ['Overview', 'The vertical, responsive and invalid field behind one toggle row.'],
    default: ['Vertical field', 'The field returns the slot; the page fills it.'],
    orientations: ['Responsive orientation', 'Label above in a narrow column, beside when wide.'],
    invalid: ['Error states', 'Invalid, required and the error message agree.'],
  } },
  'form': { summary: 'Field layout and explicit control semantics without a registry.', examples: {
    overview: ['Overview', 'Account, message and invalid form fields behind one toggle row.'],
    default: ['Account fields', 'The layout and the page control.'],
    message: ['Help message', 'A neutral note under the field.'],
    invalid: ['Validation error', 'The error replaces the message and marks the control.'],
  } },
  'alert-dialog': { summary: 'A modal warning that needs an explicit confirm or cancel.', examples: {
    overview: ['Overview', 'The delete confirmation and the media dialog behind one toggle row.'],
    default: ['Delete confirmation', 'Both actions belong to the caller.'],
    media: ['Media dialog', 'A small dialog with a media area.'],
  } },
  'sheet': { summary: 'A modal panel that enters from a desktop edge with focus trapping.', examples: {
    overview: ['Overview', 'The right and the bottom panel behind one toggle row.'],
    right: ['Right panel', 'Opens from the right with the standard close.'],
    bottom: ['Bottom panel', 'The same API on the bottom edge.'],
  } },
  'drawer': { summary: 'A modal surface that enters from a viewport edge with explicit close semantics.', examples: {
    overview: ['Overview', 'Bottom, side and disabled drawers behind one toggle row.'],
    default: ['Bottom drawer', 'The body and footer slots.'],
    sides: ['Side drawer', 'The same modal contract on the right edge.'],
    disabled: ['Disabled drawer', 'Structure stays, interaction is off.'],
  } },
  'toast': { summary: 'A single notification snapshot with no hidden timer.', examples: {
    overview: ['Overview', 'The success snapshot, the semantic types and the swipe snapshot behind one toggle row.'],
    default: ['Project saved', 'A success notification with a stable action and close.'],
    types: ['Semantic types', 'Info, warning and error through the action button.'],
    swipe: ['Swipe snapshot', 'The offset comes from the caller.'],
  } },
  'sonner': { summary: 'A notification stack whose lifecycle the caller manages.', examples: {
    overview: ['Overview', 'Single, folded and expanded stacks behind one toggle row.'],
    default: ['Single notification', 'A real toast recipe with stable ids.'],
    stack: ['Folded stack', 'Newest first, with a small offset.'],
    expanded: ['Expanded stack', 'Explicitly open for a static page.'],
  } },
  'context-menu': { summary: 'A pointer-positioned menu with actions, shortcuts, submenus and checked items.', examples: {
    overview: ['Overview', 'File actions and the item states behind one toggle row.'],
    default: ['File actions', 'Actions, shortcuts and submenus.'],
    states: ['Menu states', 'Checked, radio, disabled and destructive items.'],
  } },
  'dropdown-menu': { summary: 'An action menu positioned beside its trigger, with controlled selection.', examples: {
    overview: ['Overview', 'The account menu and the selection states behind one toggle row.'],
    default: ['Account menu', 'Actions, shortcuts and a separator.'],
    states: ['Selection state', 'Checked, radio, submenu and disabled items.'],
  } },
  'menubar': { summary: 'A persistent menu bar with caller-built popup content.', examples: {
    overview: ['Overview', 'The file menu and the item states behind one toggle row.'],
    default: ['File menu', 'Click File to open the popup.'],
    states: ['Item states', 'Checkbox, disabled and destructive items.'],
  } },
  'navigation-menu': { summary: 'Top-level navigation with caller-owned open state and overlay links.', examples: {
    overview: ['Overview', 'Products and direct content behind one toggle row.'],
    default: ['Product navigation', 'Click Products to open or close the panel.'],
    'direct-content': ['Direct content', 'A panel with no trigger indicator.'],
  } },
  'popover': { summary: 'An anchored, dismissible panel that starts no background work.', examples: {
    overview: ['Overview', 'The anchored panel and the custom content behind one toggle row.'],
    default: ['Anchored panel', 'Clicking the trigger toggles the popover.'],
    'custom-body': ['Custom content', 'A page body with its own state.'],
  } },
  'hover-card': { summary: 'A delayed preview that opens on hover and lets the pointer enter its content.', examples: {
    overview: ['Overview', 'Bottom, right and the disabled trigger behind one toggle row.'],
    default: ['Profile preview', 'The pointer stays on the anchor to open the card.'],
    sides: ['Side placement', 'Opens to the right and clamps in a narrow viewport.'],
    disabled: ['Disabled trigger', 'The card never opens.'],
  } },
  textarea: { summary: 'A multi-line text area whose editing state the caller keeps.', examples: {
    overview: ['Overview', 'Default, auto grow, selection and the field states behind one toggle row.'],
    default: ['Project description','A real multi-line value with a label and hint.'],
    grow: ['Auto grow','The box grows to five rows, then scrolls.'],
    selection: ['Selection and composition','A deterministic snapshot of selection, caret and IME.'],
    states: ['Field states','Invalid, read-only and disabled.'],
  } },
  combobox: { summary: 'An editable picker whose query, open and selected state the caller keeps.', examples: {
    overview: ['Overview', 'Framework, empty, invalid and the chips form behind one toggle row.'],
    default: ['Framework picker','The input area, popup and options.'],
    empty: ['Empty results','A stated message when nothing matches.'],
    invalid: ['Invalid state','The field is marked while the options stay usable.'],
    chips: ['Chips','Chosen values as removable chips that wrap.'],
  } },
  'input-group': { summary: 'An input snapshot combined with text, buttons, keycaps and other add-on slots.', examples: {
    overview: ['Overview', 'Domain, add-ons, buttons and states behind one toggle row.'],
    default: ['Domain input','Prefix text and a clear action.'],
    addons: ['Block add-ons','A block label, a keycap and a taller field.'],
    buttons: ['Buttons and loading','Reveal action and a spinner slot.'],
    states: ['Input states','Invalid and disabled snapshots.'],
  } },
  'multi-select': { summary: 'A searchable multi-choice picker that can create entries and remove them one by one.', examples: {
    overview: ['Overview', 'Select-and-create and the disabled form behind one toggle row.'],
    default: ['Select and create', 'Choose options or type a new tag.'],
    disabled: ['Disabled', 'Tags stay visible; editing is off.'],
  } },
  'tabs': { summary: 'Tab navigation whose selected index the caller keeps.', examples: {
    overview: ['Overview', 'Segment, icons, line and vertical behind one toggle row.'],
    icons: ['Icons', 'Icons and labels centre as one block.'],
    default: ['Segmented tabs', 'Three stable ids drive the panel.'],
    line: ['Line tabs', 'A transparent strip with a two-pixel indicator.'],
    vertical: ['Vertical tabs', 'The strip stacks beside the content.'],
  } },
  'sidebar': { summary: 'Desktop application navigation, surface variants and an icon-only collapsed state.', examples: {
    overview: ['Overview', 'Standard, floating and the icon collapse behind one toggle row.'],
    default: ['Application navigation', 'Clicking an item changes the caller page.'],
    floating: ['Floating variant', 'The official floating surface and outlined items.'],
    collapsed: ['Icon collapse', 'The page keeps the collapsed flag.'],
  } },
  'slider': { summary: 'Single-value and range sliders whose values the caller keeps.', examples: {
    overview: ['Overview', 'Volume, price range and direction/disabled behind one toggle row.'],
    default: ['Volume', 'Dragging steps by ten; activating cycles the value.'],
    range: ['Price range', 'Two stable thumb ids constrain low and high.'],
    states: ['Direction and disabled', 'A vertical slider and a disabled one.'],
  } },
  'color-picker': { summary: 'An HSV color draft the application owns, with drag, arrow keys, HEX input and apply/cancel.', examples: {
    overview: ['Overview', 'The colour picker and the alpha form behind one toggle row.'],
    default: ['Choose a color', 'Drag the hue and saturation/brightness, or type HEX.'],
    alpha: ['Alpha', 'An opacity bar and #RRGGBBAA input on a checkerboard.'],
  } },
  'avatar-editor': { summary: 'A circular or free-ratio crop surface with drag, zoom and a source rectangle.', examples: {
    overview: ['Overview', 'The circular avatar crop and the custom aspect ratio behind one toggle row.'],
    avatar: ['Circular crop', 'Drag to reposition; the wheel and buttons zoom.'],
    cover: ['Custom aspect ratio', 'The same API at 16:9.'],
  } },
  'questionnaire': { summary: 'A question card whose answers and navigation the caller keeps.', examples: {
    overview: ['Overview', 'The single and multiple choice questions behind one toggle row.'],
    'single-choice': ['Single choice', 'Pick one rendering backend and continue.'],
    'multiple-choice': ['Multiple choice', 'Toggles that never hide the answer state.'],
  } },
  'message-scroller': { summary: 'A message viewport with an externally controlled offset, a scrollbar and jump buttons.', examples: {
    overview: ['Overview', 'The message stream and the near-the-end offset behind one toggle row.'],
    default: ['Message stream', 'Earlier/later buttons and the wheel report a new offset.'],
    end: ['Near the end', 'The viewport starts at offset 72; both buttons are usable.'],
  } },
  'code-editor': { summary: 'A monospace-grid code view with line numbers, bracket matching and find marks.', examples: {
    overview: ['Overview', 'Edit, wrap, find and marks behind one toggle row.'],
    default: ['Edit code', 'One cell per character; line numbers and brackets.'],
    wrap: ['Soft wrap', 'Long lines fold at word boundaries.'],
    find: ['Find and replace', 'The bar declares hits; the page drives the session.'],
    marks: ['Marks and selection', 'Matches paint behind the text; the current one is brighter.'],
  } },
  'command': { summary: 'A controlled command palette with a query, grouped results and keyboard hints.', examples: {
    overview: ['Overview', 'Search, dialog size and empty results behind one toggle row.'],
    default: ['Command search', 'The page filters the caller results.'],
    dialog: ['Dialog size', 'Roomy rows and a caller-owned selection.'],
    empty: ['Empty results', 'A stated empty row, not a fake list.'],
  } },
  chart: { summary: 'A chart container, legend and tooltip around geometry the caller owns.', examples: {
    overview: ['Overview', 'The bare bars and the same chart with its tooltip in one window.'],
    bars: ['Commits', 'The container lays out the plot; the caller paints the bars.'],
    tooltip: ['Tooltip', 'The same series metadata feeds a production tooltip.'],
  } },
  kbd: { summary: 'Keycaps and shortcut combinations that measure their own content.', examples: {
    overview: ['Overview', 'The shortcut and the common keys in one window.'],
    default: ['Shortcut', 'A production KbdGroup joins the keys of one platform shortcut.'],
    keys: ['Common keys', 'Single keys and long labels size to their content.'],
  } },
  avatar: { summary: 'Profile pictures with initials as fallback, a status dot and overlapping groups.', examples: {
    overview: ['Overview', 'Single, sizes with fallbacks and the group in one window.'],
    default: ['Status avatar', 'Initials stand in when there is no picture.'],
    sizes: ['Sizes, fallbacks and images', 'Small, default and large, with an image replacing the initials.'],
    group: ['Avatar group', 'A fixed overlap keeps the group compact.'],
  } },
  badge: { summary: 'Status labels that size naturally to their content.', examples: {
    overview: ['Overview', 'Content width, every variant and the long labels in one window.'],
    default: ['Content-sized', 'Short labels measure their own width instead of filling a column.'],
    variants: ['Six variants', 'Default, secondary, destructive, outline, ghost and link presentations.'],
    'long-text': ['Long labels', 'Mixed Chinese and English labels wrap to the next row when needed.'],
  } },
  checkbox: { summary: 'Controlled selections, grouping and disabled states.', examples: {
    overview: ['Overview', 'Single, multiple, validation and disabled boxes in one window.'],
    default: ['Controlled checkbox', 'Click or press Space to change the application-owned selection.'],
    selection: ['Multiple selections', 'Each checkbox has a stable identity and an independent selected value.'],
    states: ['Validation and disabled states', 'The required selection shows validation feedback alongside disabled unchecked and checked controls.'],
  } },
  switch: { summary: 'Controlled settings with explicit state transitions.', examples: {
    overview: ['Overview', 'Controlled, sizes, states and shapes in one window.'],
    default: ['Controlled switch', 'Toggle a setting without hidden component-owned state.'],
    sizes: ['Two sizes', 'Compare the default and compact switch geometry.'],
    states: ['Disabled states', 'Disabled switches stay visible but do not change state.'],
  } },
  input: { summary: 'Real native editing, with an explicitly visual-only Web preview.', examples: {
    overview: ['Overview', 'Editing, placeholder, validation, disabled and read-only fields in one window.'],
    default: ['Native editing', 'The native provider connects an Editor for text, selection and IME.'],
    placeholder: ['Empty field', 'Empty values show a placeholder; native focus provides the caret.'],
    invalid: ['Validation state', 'Demo rule: any nonempty value containing @ clears the error.'],
    states: ['Disabled and read-only', 'Fixed examples never expose an editor to the native provider.'],
  } },
  dialog: { summary: 'Open, confirm and dismiss with a real modal focus scope.', examples: {
    overview: ['Overview', 'Open, confirm and destructive dialogs behind one toggle row.'],
    default: ['Open a dialog', 'Open from the trigger; confirm, cancel, close or press Escape to dismiss.'],
    confirm: ['Confirmation', 'Starts open. Tab remains in the dialog; reopen it after closing.'],
    destructive: ['Destructive action', 'Only updates local demo state. No files or other data are deleted.'],
  } },
  'code-diff': { summary: 'An aligned two-pane comparison with native editing on the right.', examples: {
    overview: ['Overview', 'The two aligned panes.'],
    default: ['Two-pane diff', 'Green marks local additions and red marks removed server content while both panes keep aligned line numbers.'],
  } },
  'code-merge': { summary: 'A three-pane comparison with an editable result and caller-owned merge actions.', examples: {
    overview: ['Overview', 'The three panes and the editable result.'],
    default: ['Three-way alignment', 'Edit the center result; the source action reports a click without automatically merging file contents.'],
  } },
  'split-button': { summary: 'Independent primary and menu actions in one joined control.', examples: {
    overview: ['Overview', 'The primary action and the menu target in one window.'],
    default: ['Save and more actions', 'The left target performs the primary action; the right target toggles the caller-owned menu state.'],
  } },
  'column-resize': { summary: 'A row of columns whose dividers drag to resize a neighbouring pair and double-click to fit the left column.', examples: {
    overview: ['Overview', 'The resizable column row.'],
    'file-list': ['File list', 'Drag a divider to move it, or double-click it to fit the column to its content.'],
  } },
  comment: { summary: "One comment of a discussion: avatar, author and time, text, action buttons and nested replies.", examples: {
    overview: ['Overview', 'One comment with a nested reply.'],
    default: ["Comment with a reply", "The actions are the page's own buttons and the replies are comments the page declares inside Replies, so a thread of any depth is one function."],
  } },
  descriptions: { summary: "Key-value pairs laid out in columns, with optional borders, vertical labels and a compact size.", examples: {
    overview: ['Overview', 'Plain, bordered and vertical layouts in one window.'],
    default: ["Detail list", "Labels come first and values after, laid out in columns per row; an entry that spans columns takes several."],
    bordered: ["Bordered", "A table look with tinted label cells; Vertical puts each label above its value."],
  } },
  tag: { summary: "Short labels with status colors, an outline, three sizes, a close button and a toggle form.", examples: {
    overview: ['Overview', 'Status, closable, checkable and the three sizes in one window.'],
    default: ["Status and outline", "Default, success, warning and danger share ui.Status; Outlined draws only the border."],
    interactive: ["Closable and checkable", "The close button removes a tag; a checkable tag is a switch whose state the page keeps."],
    sizes: ["Sizes", "Small, Default and Large; the icon and the close button scale with them."],
  } },
  timeline: { summary: "Events in the order they happened, with a dot whose color says how each went.", examples: {
    overview: ['Overview', 'The event timeline and the label column in one window.'],
    default: ["Event timeline", "The dot's color expresses the outcome; Pending adds a hollow dot at the end for what is still to come."],
    labels: ["Time column", "LabelWidth lines the times up in one column."],
  } },
  'expandable-text': { summary: "Text clipped to a number of rows, with a button to expand it and one to copy it.", examples: {
    overview: ['Overview', 'The collapsed text with expand and copy.'],
    default: ["Expand and copy", "Text over Rows rows ends in an ellipsis and Expandable adds an Expand button (Copyable also adds a button that puts the full text on the clipboard, not demonstrated here); whether it is clipped follows the width of the last paint."],
  } },
  typography: { summary: "Theme-driven roles for document text.", examples: {
    overview: ['Overview', 'Hierarchy, content roles and muted emphasis in one window.'],
    hierarchy: ["Heading levels", "The sizes and weights of H1 to H4."],
    content: ["Body roles", "Paragraph, lead, large and small body text."],
    muted: ["Emphasis and muted", "Body text, emphasized text and muted notes."],
  } },
  alert: { summary: "A notice that stays in the page: a status icon, a title and a description, with an optional action and close button.", examples: {
    overview: ['Overview', 'The four statuses, the action and the banner in one window.'],
    default: ["Description", "An ordinary notice with a supporting description."],
    variants: ["Statuses", "Default, success, warning and danger share ui.Status, with colors from the theme."],
    actions: ["Action, close and banner", "Action and Closable add buttons to the notice, and a closed notice stays closed; Banner drops the rounded corners and side rims for the top of a page."],
  } },
  empty: { summary: "A centered figure, title and description for when there is nothing to show.", examples: {
    overview: ['Overview', 'The plain and the boxed empty state in one window.'],
    default: ["No projects", "The icon is drawn directly above the title, with room below for a button."],
    icon: ["Icon container", "Boxed puts the icon in a muted rounded square."],
  } },
  'progress-ring': { summary: "Circular progress: fills clockwise in proportion, can take a status color, or spin without end.", examples: {
    overview: ['Overview', 'Ring, status, indeterminate and segments.'],
    default: ["Ring and status colors", "Segments splits a bar into parts, the first ones filled in proportion; Circle draws the bar as a ring, Status fills it in the success, warning or danger color; an Indeterminate ring turns continuously and stands still when the system asks for reduced motion."],
  } },
  result: { summary: "The outcome page of a task: a large status icon, a title, a description and what to do next.", examples: {
    overview: ['Overview', 'The success and the failure result page in one window.'],
    default: ["Success", "The status decides the icon and the color; the action area holds the next step's buttons."],
    failure: ["Failure and warning", "Danger and warning follow the same ui.Status."],
  } },
  'date-picker': { summary: "Choose a date: a button shows it and opens a calendar, with a range limit and keyboard support.", examples: {
    overview: ['Overview', 'A free date and the limited range in one window.'],
    default: ["Choose a date", "The calendar opens on the chosen date, or today; arrow keys move, PageUp and PageDown change the month, Enter chooses."],
    range: ["Limited range", "Dates outside Min and Max are dimmed and cannot be chosen; FirstWeekday sets the first day of the week."],
  } },
  'input-number': { summary: "Number entry with step buttons and arrow keys, and a configurable range and number of decimals.", examples: {
    overview: ['Overview', 'The ranged number and the decimals with the read-only total behind one toggle row.'],
    default: ["Number with a range", "Enter applies a typed number, and so does leaving the field; a number out of range is clamped. Up and Down step, PageUp and PageDown by ten times."],
    decimals: ["Decimals and read only", "The decimals follow the step; ReadOnly only shows the number."],
  } },
  rate: { summary: "A star rating: click to choose, half stars and clearing are optional, and a read-only one only shows the score.", examples: {
    overview: ['Overview', 'The plain rating, the half-star rating and the read-only average in one window.'],
    default: ["Star rating", "Click to choose and click the chosen star to clear it; hovering previews and the arrow keys adjust."],
    half: ["Half stars and read only", "AllowHalf takes half stars; ReadOnly only shows the score."],
  } },
  'select-groups': { summary: "Heading rows between the groups of a select's list.", examples: {
    overview: ['Overview', 'The grouped option list.'],
    default: ["Grouped options", "SelectGroups adds a heading row before the first option of each group; a heading is not an option, so it cannot be focused, clicked or found by typing, and Picked, DisabledOptions and Icons still use the options' own indexes. Options must be sorted by group."],
  } },
  'slider-marks': { summary: "Ticks and text marks along a slider's track.", examples: {
    overview: ['Overview', 'The slider with labelled stops.'],
    default: ["Slider with marks", "Marks draws a dot on the track for each value and puts its text below; a horizontal slider with text grows taller to make room."],
  } },
  'time-picker': { summary: "Choose a time: hour and minute columns, optionally seconds, taking effect at once on click or arrow keys.", examples: {
    overview: ['Overview', 'Time and the seconds form in one window.'],
    default: ["Choose a time", "The wheel scrolls a column and a click chooses a number; Up and Down change the current column, Left and Right switch columns, Enter closes."],
    seconds: ["With seconds", "Seconds adds a column; SecondStep limits the step of the seconds."],
  } },
  transfer: { summary: "Move items between two lists, with select-all and disabled items.", examples: {
    overview: ['Overview', 'The two lists and the move.'],
    default: ["Move between two lists", "Tick items and press the button between the lists to move them; the tick in a list's head ticks or clears all of it; disabled items are never ticked or moved."],
  } },
  'image-preview': { summary: "A dialog to look at a picture larger than its thumbnail: zoom, fit, actual size and drag to pan.", examples: {
    overview: ['Overview', 'The thumbnail and the opened preview.'],
    default: ["Thumbnail and preview", "The thumbnail is the page's own control and calls Open when it is pressed; the wheel, + and - zoom, 0 fits again, a drag pans and Escape closes."],
  } },
  mentions: { summary: "A text field that offers people or tags after a trigger such as @, and writes the chosen one in place of what was typed.", examples: {
    overview: ['Overview', 'The mention field and its options.'],
    default: ["Type @ to mention", "Type @ and a few letters at the start of a word and the list filters by what the labels contain; Up and Down move, Enter or Tab chooses, Escape closes, and pressing an option does not take the keyboard from the field."],
  } },
  tour: { summary: "A guided tour: a note beside one control of the page at a time, with the rest of the window dimmed around it.", examples: {
    overview: ['Overview', 'The tour steps pointing at the page.'],
    default: ["Step by step", "The page names the control of each step with Target as it declares it and declares View last; only Finish counts as finishing, while Skip, Escape and a press outside just leave."],
  } },
  statistic: { summary: "One number as a reading: a muted title and a large value, with decimals, digit groups, a prefix and a suffix.", examples: {
    overview: ['Overview', 'The values, status colours and the missing-data dash in one window.'],
    default: ["Number readings", "Only the number itself; Precision sets the decimals, Group adds digit groups, Status colors the value, and NaN or an infinity shows as a dash."],
  } },
  'input-tag': { summary: "Enter several short values as tags: Enter or a comma adds one, Backspace in the empty field removes the last.", examples: {
    overview: ['Overview', 'The tag field with add and remove.'],
    default: ["Enter several values", "The control only reports what was added and removed and the page keeps the list; a duplicate, a blank or a value past the limit is refused and the field shows its invalid look."],
  } },
  autocomplete: { summary: "A text field that suggests completions while typing, with the value still free text.", examples: {
    overview: ['Overview', 'The field and its suggestions.'],
    default: ["Suggestions and free text", "Up and Down move, Enter or Tab chooses, Escape closes; with nothing highlighted Enter is left to the page, and text outside the options is kept. Unlike a Combobox the value is not limited to the options."],
  } },
  indicator: { summary: "A count or a dot pinned to the corner of a control, such as an unread count.", examples: {
    overview: ['Overview', 'Counts and status dots on icons and avatars.'],
    default: ["Count and dot", "A count above Max reads \"Max+\" and zero shows nothing unless ShowZero is set; Dot uses a small dot instead. The mark takes no room, so the control does not move."],
  } },
  'overflow-list': { summary: "A row of icon actions that shows as many as fit and puts the rest in a More menu.", examples: {
    overview: ['Overview', 'The same actions at three widths.'],
    default: ["Folding with the width", "The same actions at three widths: those that fit stay in the row, the rest move from the end into the More menu with their disabled state kept; Min keeps at least that many in the row."],
  } },
  upload: { summary: "File upload: drop or choose files, with a list showing progress, retry on failure and removal.", examples: {
    overview: ['Overview', 'The drop area with its files.'],
    default: ["Drop or choose files", "The control only chooses and shows; the page does the transfer and tells the control how far each file is through Status and Progress."],
  } },
  card: { summary: "A uniform surface and spacing around content the caller lays out.", examples: {
    overview: ['Overview', 'The medium and the compact card in one window.'],
    default: ["Project summary", "The default card holds a title, a figure and a footer."],
    compact: ["Compact card", "Size: Small reduces the padding and spacing."],
  } },
  'labeled-divider': { summary: "A divider with one word on it, centered or near one end.", examples: {
    overview: ['Overview', 'Centred and start-aligned labels.'],
    default: ["Divider with text", "A word in the middle of the line or near one end, such as the \"or\" between two ways to sign in."],
  } },
  anchor: { summary: "An in-page table of contents: a list of links to the sections of a long page, with a rail marking the one in view.", examples: {
    overview: ['Overview', 'The page table of contents.'],
    default: ["Table of contents", "A click on a link makes the page scroll to its section and tell the control which one is current; Level indents nested headings."],
  } },
  breadcrumb: { summary: "Hierarchy navigation with links, a collapsed middle and the current place.", examples: {
    overview: ['Overview', 'The full path and the collapsed path in one window.'],
    default: ["Project path", "The caller owns what a link does; the last item only marks where the user is."],
    overflow: ["Collapsed path", "Max puts the middle levels behind an ellipsis that opens a menu to choose from."],
  } },
  'editable-tabs': { summary: "A strip of tabs that can be closed, added and scrolled, like an editor's or a terminal's.", examples: {
    overview: ['Overview', 'Close-and-add and the overflow strip behind one toggle row.'],
    default: ["Close and add", "A tab is as wide as its title; the \u00d7 or a middle click or Delete closes it and + adds one. The control only reports, and the page keeps the tabs; a pinned tab has no close button."],
    overflow: ["Overflow scrolling", "A strip longer than its room scrolls with the wheel and keeps the current tab in view."],
  } },
  pagination: { summary: "Compact paging in which the caller keeps the current page.", examples: {
    overview: ['Overview', 'Pages, total and jump, per page and boundaries behind one toggle row.'],
    default: ["Page navigation", "Previous, the page numbers and Next update the current page together."],
    pager: ["Total and jump", "Total lays out the window of page numbers itself and keeps the page in range; typing a page number and pressing Enter jumps to it."],
    sizes: ["Rows per page", "Changing the rows per page keeps the first visible row in view."],
    boundaries: ["Boundary states", "On the first page Previous is disabled, and the ellipsis stays."],
  } },
  steps: { summary: "The stages of a task in order: finished, current, not yet started and failed.", examples: {
    overview: ['Overview', 'Horizontal, compact and the vertical error bar in one window.'],
    default: ["Horizontal steps", "Finished steps are ticked and the current one is highlighted; a clickable strip changes the current step with a click or the keyboard."],
    vertical: ["Vertical, dots and error", "Laid out vertically with dot markers; a current step that failed is shown in the danger color."],
  } },
  popconfirm: { summary: "A light confirmation next to a button: a question, an optional explanation and two answers.", examples: {
    overview: ['Overview', 'The trigger and the inline confirmation.'],
    default: ["Confirm a delete", "The button opens the question; confirming or canceling closes it, and Esc or a click outside closes it without answering. An irreversible consequence should still use AlertDialog."],
  } },
};

const chineseSections: Record<string, Record<string, Omit<Section, 'ID'>>> = {
  list: {
    usage: { Title: '页面层列表', Text: '示例调用页面层的 ui.List：行是应用声明的元素，列表负责虚拟化、选择、键盘、typeahead、吸顶分组、拖动排序和横向滚动；模型持有 ListState、选择集合与行数据。', Items: ['名称、大小与修改时间并排，行宽大于列表时可横向滚动。', 'Header 标出的分组标题在滚动时留在顶部，直到下一组标题把它顶走。', 'Selection 让点击与 Shift、Primary 组合选择多行；Reorder 在放下后由应用改数据。'] },
    keyboard: { Title: '键盘与状态', Text: '方向键、Home、End 和翻页键移动并选择，Shift 扩展，Primary+方向键只移动；Enter 或双击报告 Submitted，输入行名开头会跳到该行。', Items: ['行是列表的选项，Tab 只停一次，落在键盘所在的行。', '焦点、悬停、按下和滚动状态由页面与 Canvas 提供，应用不重复保存。'] },
  },
  dock: {
    usage: { Title: '矩形布局', Text: 'Dock 将调用方持有的面板排布在内容区域的左侧、右侧和底部。它只返回几何位置；面板绘制、缩放、拖动与状态均由调用方负责。', Items: ['空间不足时，Rank 值较小的面板优先保留位置；Extent 和 Min 分别控制首选尺寸与最小尺寸。', '底部面板共用一个区域，每个面板都必须有足够的 Span。', 'DockDropAt 会在放置区域内选择最近的边缘；DockPreview 返回对应的预览轮廓。'] },
  },
  button: {
    usage: { Title: '用法', Text: '示例用 ui.Button(c, "标签") 声明按钮；Clicked 在同一条声明里返回点击或键盘激活。重绘时元素按位置或 Key 保持身份，状态由应用持有。', Items: ['Default、Secondary、Outline、Ghost、Destructive、Link 共用同一个交互模型。', '按钮默认按标签测量宽度；需要固定尺寸时用 Width。', 'XSmall、Small、Large 与图标尺寸由显式选项指定；纯图标按钮也需要可访问名称。'] },
    keyboard: { Title: '键盘与状态', Text: 'Tab 移动焦点，Enter 或空格激活可用按钮。鼠标获得焦点时不显示键盘焦点环。', Items: ['禁用控件不能激活，也不参与焦点遍历。', '悬停、按下和焦点状态直接读取 Canvas，不重复保存在应用状态里。'] },
  },
  badge: {
    usage: { Title: '默认按内容确定宽度', Text: 'PaintBadge 测量文本并返回实际边界。传入起点即可，无需让徽章撑满容器。', Items: ['Default 用于强调，Secondary 更弱，Outline 使用描边，Destructive 表示错误状态。', '长文本示例包含中英文混排；各平台的系统字体度量可能不同。'] },
    keyboard: { Title: '语义', Text: '徽章是标签，不是按钮；不接受焦点，也不创建点击目标。需要执行操作时请使用按钮。', Items: [] },
  },
  checkbox: {
    usage: { Title: '受控选择', Text: '应用持有 checked 布尔值。BeginCheckbox 读取它、声明复选框语义并绘制当前状态；点击回调负责改变状态。', Items: ['每个复选框都需要稳定 ID 和明确标签。', 'Disabled 与 Invalid 是显示和交互选项，不管理校验业务状态。', '当前 API 未实现不确定态，示例不会伪造该能力。'] },
    keyboard: { Title: '键盘与可访问性', Text: 'Tab 聚焦可用复选框；空格或 Enter 与点击使用同一个状态回调。选中值通过语义树暴露。', Items: [] },
  },
  switch: {
    usage: { Title: '明确的开关状态', Text: 'BeginSwitch 读取应用持有的布尔值。Label 命名控件，Small 改变紧凑尺寸，不创建不同的状态模型。', Items: ['开关适合立即生效的设置，不应用来确认操作。', '禁用开关仍然可见，但不会改变状态。', '浏览器展示最终状态；原生过渡时序应在原生示例中验证。'] },
    keyboard: { Title: '键盘与状态', Text: 'Tab 聚焦可用开关，Enter 或空格通过点击处理器切换状态。颜色由静态类型的主题 token 决定。', Items: [] },
  },
  input: {
		usage: { Title: '文本由应用持有', Text: 'PaintInput 绘制输入快照与命中区域。Web 与原生文本桥接连接同一个由调用方持有的 Go Editor；Editor 保存文本、选区与组合输入，各平台只负责传递文本系统事件。', Items: ['仅在字段真正拥有平台编辑焦点时隐藏静态文字。', '失焦时，在关闭平台编辑器的同一帧将当前文本重新绘制为静态标签。', 'InputSnapshot 的选区使用 UTF-8 字节偏移，平台文本事件使用 rune 索引，两者不可混用。'] },
		keyboard: { Title: '编辑与限制', Text: 'Web 与原生示例通过同一个 Go Editor 处理插入、退格、删除、左右移动、Shift 扩选与组合输入。macOS 还支持点击定位、拖动选区和 Command-A。', Items: ['单行输入中 Tab 用于切换焦点，不插入制表符。', '只读和禁用示例不启用平台编辑器。', '浏览器与桌面桥接仅事件传输方式不同，应用文本状态始终由同一份 Go 状态持有。', '各平台的剪贴板快捷键、撤销重做和多行编辑需要分别验证。'] },
  },
  dialog: {
    usage: { Title: '真实模态焦点范围', Text: 'BeginDialog 绘制遮罩并保持图层和焦点范围有效；绘制内容，用 Actions 排布页脚按钮（每个按钮宽度只按自己的文字，按给定顺序靠右排列），再调用 End。应用持有 open 状态与各操作 ID。', Items: ['触发、关闭、取消、确认使用不同的稳定 ID。', '打开后限制键盘焦点遍历；关闭时尽可能恢复原先焦点。', '本示例不通过点击遮罩关闭，请使用按钮或 Escape。确认与危险操作示例默认打开。'] },
    keyboard: { Title: '打开、确认与关闭', Text: '打开后使用 Tab 遍历操作，Escape 取消，或点击 Confirm / Cancel。结果只更新预览，不执行外部操作。', Items: [] },
  },
  'code-diff': {
    usage: { Title: '行对齐的源码对比', Text: 'CodeDiff 根据调用方持有的 CodeDiffResult 绘制两栏并同步滚动。左栏是固定基准版本，右栏连接与 CodeEditor、Textarea 相同的平台文本编辑器。', Items: ['用 DiffCodeLines 生成新增、删除与修改行，不改变任一源码字符串。', '长行共享横向偏移，两栏共享纵向偏移。', '新增和删除行除背景色外，还提供符号与行号提示。'] },
    keyboard: { Title: '编辑与滚动', Text: '右栏保留基于字节偏移的选区、组合输入与插入点位置，左栏保持只读对齐。', Items: ['鼠标滚轮和滚动条拖动会更新共享偏移。', '只读预览不向平台暴露编辑器。', '应用应合并高频重算并丢弃较旧文本产生的结果。'] },
  },
  'code-merge': {
    usage: { Title: '调用方对齐的三份源码', Text: 'CodeMerge 将 Current 和 Incoming 显示在可编辑 Result 两侧，三栏共享行网格。', Items: ['提供拆分的源码和对齐行；结果被编辑后应重新计算对齐。', '行号栏按钮提供稳定 ID 和行位置，由调用方决定接受改动的效果。', '冲突检测、剩余冲突数和解决策略不属于视图。'] },
    keyboard: { Title: '编辑与滚动', Text: 'Result 使用与 CodeDiff 相同的原生文本输入、选区与输入法接线。', Items: ['三栏共享纵向滚动。', '预览的操作只记录点击，不会偷偷合并文件。'] },
  },
  'split-button': {
    usage: { Title: '两个独立操作', Text: 'SplitButton 用一个相连外观绘制主操作与菜单触发区，同时声明两个稳定 ID。调用 Paint 后通过 Clicked 分别读取结果。', Items: ['主操作与菜单两半具有独立的悬停、焦点、按下和禁用语义。', 'Open 由调用方持有，并作为菜单触发区的展开状态暴露。', '当菜单用于选择一个主要结果的不同方式时使用 SplitButton。'] },
    keyboard: { Title: '键盘与可访问性', Text: 'Tab 分别到达每个可用半区；Enter 与空格通过和鼠标相同的命中路径激活当前焦点。', Items: ['没有可见文字的菜单触发区必须设置 MenuLabel。', '禁用控件仍然可见并暴露禁用语义。', '菜单内容、关闭与焦点恢复由应用负责。'] },
  },
};

const ownership: Omit<Section, 'ID'> = {
  Title: '同一份源码，两种预览',
  Text: '展示的代码来自构建时实际编译的 Go 示例文件，依赖 internal/componentdemo 中的 State，并非独立 main 程序。原生命令运行完整示例包。',
  Items: ['每个示例的重置仅创建新的预览实例，不修改生产组件。', '源码指纹标识 Go 构建输入，不是发布版本或跨平台一致性承诺。', 'Astro 开发服务在 Go 源码变更后重新编译并刷新页面。失败时保留上次成功预览；部署后的静态网站必须重新构建发布。'],
};

function englishLabel(value: string): string {
  return value.split('-').map(word => word ? word[0].toUpperCase() + word.slice(1) : word).join(' ');
}

export function localizePage(page: Page, locale: Locale): Page {
  const translation = englishComponents[page.ID];
  const examples = page.Examples.map(example => {
    const translated = translation?.examples[example.ID] ?? [englishLabel(example.ID), `${page.Title} ${englishLabel(example.ID).toLowerCase()} example rendered by the production Go component.`];
    return { ...example, Title: locale === 'en' ? translated[0] : example.Title,
      Description: locale === 'en' ? translated[1] : example.Description };
  });
  return { ...page, Summary: locale === 'en' ? translation?.summary ?? `${page.Title} source-owned component states rendered by the production Go API.` : page.Summary, Examples: examples,
    Sections: page.Sections.map(section => {
      if (locale === 'en') return section;
      const translated = section.ID === 'source-ownership' ? ownership : chineseSections[page.ID]?.[section.ID];
      if (!translated) throw new Error(`Missing section translation: ${page.ID}/${section.ID}`);
      return { ID: section.ID, ...translated };
    }),
    Capabilities: locale === 'en' ? page.Capabilities : page.Capabilities.map(capability => {
      const translated: Record<string, [string, string]> = {
        macOS: ['原生预览', 'AppKit + Metal。请在本机验证系统字体、焦点与可访问性。'],
        Windows: ['实验性', '原生运行器通过交叉编译；本文档不是 Windows 真机验证报告。'],
        Linux: ['暂不可用', '当前 Linux 后端尚不能运行这些 Canvas 组件示例。'],
		Web: page.ID === 'input' ? ['交互式文本输入', '浏览器输入、选区与 IME 连接到原生预览使用的同一个应用持有 Go Editor。'] : ['WebGL2 预览（Canvas2D 回退）', '同一份 Go 示例编译为 WASM，优先用 WebGL2 绘制，不可用时回退 Canvas2D；不是 HTML/CSS 仿制，不能据此推断原生性能。'],
      };
      if (!translated[capability.Platform]) throw new Error(`Missing platform translation: ${capability.Platform}`);
      return { Platform: capability.Platform, Status: translated[capability.Platform][0], Detail: translated[capability.Platform][1] };
    }),
  };
}
