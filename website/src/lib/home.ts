import type { Locale } from './i18n';
import type { homepageFigures } from './figures';

type HomepageMeasure = typeof homepageFigures[number]['id'];

const english = {
  title: 'Viva — native desktop applications in Go',
  summary: 'Viva is a Go framework for native desktop applications on macOS, Windows and Linux, with direct access to system windows and GPU rendering.',
  heading: 'Native desktop\napps in Go.',
  lead: 'Viva is an open-source Go framework that uses system windows and GPU rendering directly.',
  start: 'Get started',
  tryComponents: 'Try the components',
  exampleHeading: 'Command palette',
  exampleSource: 'View Go source',
  exampleRuntime: 'WebAssembly preview',
  exampleDocs: 'Command component documentation',
  exampleAlt: 'The Viva command palette showing Open workspace, Create window, and Pin current view.',
  runExample: 'Run example',
  resourcesHeading: 'Developer resources',
  resources: {
    programmingModel: { title: 'Programming model', description: 'Understand state, events and declarative layout.' },
    components: { title: 'Component catalog', description: 'Try live examples and read their Go source.' },
    api: { title: 'API reference', description: 'Find packages, exported types and functions.' },
  },
  platformsLink: 'Platform details for macOS, Windows and Linux',
  measuredHeading: 'Runtime benchmarks',
  measuredLink: 'macOS results and methodology',
  measures: {
    idle: { label: 'GPU submissions while idle', unit: '' },
    unchanged: { label: 'Unchanged 10,000-node scene', unit: 'ns' },
    update: { label: 'Update a single node', unit: 'ns' },
  } satisfies Record<HomepageMeasure, { label: string; unit: string }>,
  showcaseHeading: 'Applications built with Viva',
  allApplications: 'View the showcase',
  featuredCase: 'View the Motty showcase',
  featuredDescription: 'A native SSH workspace with a terminal, SFTP, port forwarding and remote desktop in one window.',
  viewSource: 'View source',
};

const chinese: typeof english = {
  title: 'Viva — 用 Go 写原生桌面应用',
  summary: 'Viva 是面向原生桌面应用的开源 Go 框架，直接使用 macOS、Windows 和 Linux 的系统窗口与 GPU 渲染。',
  heading: '用 Go 写\n原生桌面应用',
  lead: 'Viva 是开源 Go 桌面框架，直接使用系统窗口与 GPU 渲染。',
  start: '开始使用',
  tryComponents: '试用组件',
  exampleHeading: '命令面板',
  exampleSource: '查看 Go 源码',
  exampleRuntime: 'WebAssembly 预览',
  exampleDocs: '命令面板组件文档',
  exampleAlt: 'Viva 命令面板，显示打开工作区、新建窗口和固定当前视图。',
  runExample: '运行示例',
  resourcesHeading: '开发资源',
  resources: {
    programmingModel: { title: '编程模型', description: '了解状态、事件和声明式布局。' },
    components: { title: '组件目录', description: '运行组件示例，查看用法与 Go 源码。' },
    api: { title: 'API 参考', description: '查找各个包和导出的类型、函数。' },
  },
  platformsLink: 'macOS、Windows 和 Linux 平台详情',
  measuredHeading: '运行时实测',
  measuredLink: 'macOS 基准与复现方法',
  measures: {
    idle: { label: '空闲时的 GPU 提交', unit: '次' },
    unchanged: { label: '万节点不变场景', unit: 'ns' },
    update: { label: '更新单个节点', unit: 'ns' },
  },
  showcaseHeading: '用 Viva 构建的应用',
  allApplications: '所有应用案例',
  featuredCase: '查看 Motty 应用案例',
  featuredDescription: '原生 SSH 工作台，在同一个窗口里使用终端、SFTP、端口转发和远程桌面。',
  viewSource: '查看源码',
};

export const home = { zh: chinese, en: english } as const;
export function homeText(locale: Locale): typeof english {
  return home[locale];
}
