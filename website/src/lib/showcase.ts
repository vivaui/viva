import type { Locale } from './i18n';

// Applications that ship on Viva. Each entry is a name, two sentences and the
// facts a reader checks before following a link. The page stays a list, not a
// case study, until one application has more to say than this.
export interface ShowcaseFact { label: string; value: string }
export interface ShowcaseLink { label: string; href: string; primary?: boolean }

// The schema.org node the page publishes for the application. It is the same in
// both languages, so the two dictionaries have to agree on it.
export interface ShowcaseSchema {
  url: string;
  applicationCategory: string;
  applicationSubCategory: string;
  operatingSystem: string;
  license: string;
  codeRepository: string;
  downloadUrl?: string;
}

export interface ShowcaseCase {
  slug: string;
  name: string;
  tagline: string;
  summary: string;
  facts: ShowcaseFact[];
  links: ShowcaseLink[];
  heroAlt: string;
  heroCaption: string;
  schema: ShowcaseSchema;
}

export interface ShowcaseText {
  title: string;
  summary: string;
  fullSize: string;
  cases: ShowcaseCase[];
}

const markstack = {
  url: 'https://github.com/caichangqing1120/markstack',
  applicationCategory: 'ProductivityApplication',
  applicationSubCategory: 'Markdown editor',
  operatingSystem: 'macOS, Windows, Linux',
  license: 'https://www.apache.org/licenses/LICENSE-2.0',
  codeRepository: 'https://github.com/caichangqing1120/markstack',
  downloadUrl: 'https://github.com/caichangqing1120/markstack/releases',
} satisfies ShowcaseSchema;

const vivapad = {
  url: 'https://github.com/caichangqing1120/vivapad',
  applicationCategory: 'DeveloperApplication',
  applicationSubCategory: 'Text editor',
  operatingSystem: 'macOS, Windows, Linux',
  license: 'https://www.apache.org/licenses/LICENSE-2.0',
  codeRepository: 'https://github.com/caichangqing1120/vivapad',
  downloadUrl: 'https://github.com/caichangqing1120/vivapad/releases',
} satisfies ShowcaseSchema;

const lithe = {
  url: 'https://lithe.top/',
  applicationCategory: 'DeveloperApplication',
  applicationSubCategory: 'IDE',
  operatingSystem: 'macOS, Windows, Linux',
  license: 'https://www.apache.org/licenses/LICENSE-2.0',
  codeRepository: 'https://github.com/1lck/Lithe-IDEA',
  downloadUrl: 'https://github.com/1lck/Lithe-IDEA/releases',
} satisfies ShowcaseSchema;

const memodock = {
  url: 'https://memodockai.com/',
  applicationCategory: 'ProductivityApplication',
  applicationSubCategory: 'AI conversation and memory manager',
  operatingSystem: 'macOS, Windows',
  license: 'https://www.apache.org/licenses/LICENSE-2.0',
  codeRepository: 'https://github.com/Evvvvvvvan/MemoDock',
  downloadUrl: 'https://github.com/Evvvvvvvan/MemoDock/releases',
} satisfies ShowcaseSchema;

const english: ShowcaseText = {
  title: 'Showcase',
  summary: 'Desktop apps built with Viva include Motty for SSH, Tinglan for music, GoIM for LAN messaging, Reva for API testing, MarkStack for Markdown, VivaPad for text and logs, the Lithe IDE, and MemoDock for AI chat history and memory.',
  fullSize: 'Full size',
  cases: [
    {
      slug: 'motty',
      name: 'Motty',
      tagline: 'A native SSH workspace.',
      summary: 'A terminal, SFTP, port forwarding, remote desktops and an AI assistant in one native window, with no Electron runtime.',
      facts: [
        { label: 'Built with', value: 'Go · Viva' },
        { label: 'Licence', value: 'Apache-2.0' },
        { label: 'Platforms', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'Visit motty.page', href: 'https://motty.page', primary: true },
        { label: 'Source on GitHub', href: 'https://github.com/t8y2/motty' },
        { label: 'Download', href: 'https://github.com/t8y2/motty/releases' },
      ],
      heroAlt: 'Motty\'s window with a file panel, an SSH terminal and the AI assistant side by side.',
      heroCaption: 'Motty on macOS; the interface is shown in Chinese.',
      schema: {
        url: 'https://motty.page/',
        applicationCategory: 'DeveloperApplication',
        applicationSubCategory: 'SSH client',
        operatingSystem: 'macOS, Windows, Linux',
        license: 'https://www.apache.org/licenses/LICENSE-2.0',
        codeRepository: 'https://github.com/t8y2/motty',
        downloadUrl: 'https://github.com/t8y2/motty/releases',
      },
    },
    {
      slug: 'tinglan',
      name: 'Tinglan',
      tagline: 'An unofficial, experimental Huawei Music client.',
      summary: 'The library, playlists and lyrics in a native window, with twelve themes and a player that can stay docked.',
      facts: [
        { label: 'Built with', value: 'Go · Viva' },
        { label: 'Licence', value: 'AGPL-3.0-only' },
        { label: 'Platform', value: 'macOS (Apple silicon)' },
      ],
      links: [
        { label: 'Source on GitHub', href: 'https://github.com/talongao/tinglan', primary: true },
        { label: 'Issues', href: 'https://github.com/talongao/tinglan/issues' },
      ],
      heroAlt: 'Tinglan\'s lyrics page, with album art on the left and Cantonese lyrics with transliteration on the right.',
      heroCaption: 'Tinglan on macOS. Album art and lyrics belong to their respective owners.',
      schema: {
        url: 'https://github.com/talongao/tinglan',
        applicationCategory: 'MultimediaApplication',
        applicationSubCategory: 'Music player',
        operatingSystem: 'macOS',
        license: 'https://www.gnu.org/licenses/agpl-3.0.html',
        codeRepository: 'https://github.com/talongao/tinglan',
      },
    },
    {
      slug: 'goim',
      name: 'GoIM',
      tagline: 'Local network messaging and file sharing.',
      summary: 'Devices on the same LAN discover each other directly for chat, voice calls, file sharing and shared printing, with local history and browser access.',
      facts: [
        { label: 'Built with', value: 'Go · Viva' },
        { label: 'Licence', value: 'Apache-2.0' },
        { label: 'Platforms', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'Visit website', href: 'https://ytltt.cn/goim/', primary: true },
        { label: 'Source on GitHub', href: 'https://github.com/Ezreal-byte/GoIM' },
        { label: 'Download', href: 'https://github.com/Ezreal-byte/GoIM/releases' },
      ],
      heroAlt: 'GoIM\'s dark-mode chat window with an inline image, a file transfer card and the chat files panel.',
      heroCaption: 'GoIM in dark mode with the English interface.',
      schema: {
        url: 'https://ytltt.cn/goim/',
        applicationCategory: 'CommunicationApplication',
        applicationSubCategory: 'LAN messenger',
        operatingSystem: 'macOS, Windows, Linux',
        license: 'https://www.apache.org/licenses/LICENSE-2.0',
        codeRepository: 'https://github.com/Ezreal-byte/GoIM',
        downloadUrl: 'https://github.com/Ezreal-byte/GoIM/releases',
      },
    },
    {
      slug: 'reva',
      name: 'Reva',
      tagline: 'A local, account-free desktop API client.',
      summary: 'Debug HTTP, GraphQL, WebSocket and gRPC requests in one native window, with request collections and environments stored locally.',
      facts: [
        { label: 'Built with', value: 'Go · Viva' },
        { label: 'Licence', value: 'Apache-2.0' },
        { label: 'Platforms', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'Source on GitHub', href: 'https://github.com/runbrick/Reva', primary: true },
        { label: 'Download', href: 'https://github.com/runbrick/Reva/releases' },
      ],
      heroAlt: 'Reva with a collection of requests on the left, a request editor in the middle and a JSON response on the right.',
      heroCaption: 'Reva on Windows in English, showing an HTTP request and its JSON response.',
      schema: {
        url: 'https://github.com/runbrick/Reva',
        applicationCategory: 'DeveloperApplication',
        applicationSubCategory: 'API client',
        operatingSystem: 'macOS, Windows, Linux',
        license: 'https://www.apache.org/licenses/LICENSE-2.0',
        codeRepository: 'https://github.com/runbrick/Reva',
        downloadUrl: 'https://github.com/runbrick/Reva/releases',
      },
    },
    {
      slug: 'markstack',
      name: 'MarkStack',
      tagline: 'A Markdown editor for long-form writing.',
      summary: 'MarkStack adjusts spacing between Chinese and English as you write, preserving the original Markdown. Export to PDF, DOCX or HTML.',
      facts: [
        { label: 'Built with', value: 'Go · Viva' },
        { label: 'Licence', value: 'Apache-2.0' },
        { label: 'Platforms', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'Source on GitHub', href: markstack.codeRepository, primary: true },
        { label: 'Download', href: markstack.downloadUrl },
      ],
      heroAlt: 'MarkStack showing a file list, an outline and a Markdown draft with tags, headings and a highlighted tip.',
      heroCaption: 'An English draft in MarkStack.',
      schema: markstack,
    },
    {
      slug: 'vivapad',
      name: 'VivaPad',
      tagline: 'A text editor for code and large log files.',
      summary: 'Format pasted JSON, compare two drafts side by side or merge logs from several servers into a single timeline.',
      facts: [
        { label: 'Built with', value: 'Go · Viva' },
        { label: 'Licence', value: 'Apache-2.0' },
        { label: 'Platforms', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'Source on GitHub', href: vivapad.codeRepository, primary: true },
        { label: 'Download', href: vivapad.downloadUrl },
      ],
      heroAlt: 'VivaPad’s command palette over a Go file, with shortcuts for formatting, searching and filtering logs.',
      heroCaption: 'VivaPad’s Chinese command palette.',
      schema: vivapad,
    },
    {
      slug: 'lithe',
      name: 'Lithe',
      tagline: 'A lightweight, pluggable native IDE.',
      summary: 'A native editor, project tree, Git history and plugin marketplace in one window, with a Rust core and language support installed on demand.',
      facts: [
        { label: 'Built with', value: 'Go · Viva · Rust' },
        { label: 'Licence', value: 'Apache-2.0' },
        { label: 'Platforms', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'Visit lithe.top', href: 'https://lithe.top', primary: true },
        { label: 'Source on GitHub', href: lithe.codeRepository },
        { label: 'Download', href: lithe.downloadUrl },
      ],
      heroAlt: 'Lithe’s dark workbench with the project tree, a Python editor, the build panel and Search Everywhere results.',
      heroCaption: 'Lithe on macOS; the interface is shown in Chinese.',
      schema: lithe,
    },
    {
      slug: 'memodock',
      name: 'MemoDock',
      tagline: 'Switch AIs. Keep your chats and memories.',
      summary: 'MemoDock saves your chats on your computer. Pick up a conversation with another AI, or bring just the preferences you’ve shared and the decisions you’ve made.',
      facts: [
        { label: 'Built with', value: 'Go · Viva' },
        { label: 'Licence', value: 'Apache-2.0' },
        { label: 'Platforms', value: 'macOS · Windows' },
      ],
      links: [
        { label: 'Website', href: memodock.url, primary: true },
        { label: 'GitHub', href: memodock.codeRepository },
        { label: 'Download', href: memodock.downloadUrl },
      ],
      heroAlt: 'Four preferences selected from Claude, DeepSeek and Gemini chats, with a handoff showing the source of each preference on the right.',
      heroCaption: 'A sample project on macOS with four preferences from three AI assistants.',
      schema: memodock,
    },
  ],
};

const chinese: ShowcaseText = {
  title: '案例',
  summary: '用 Viva 构建的桌面应用，涵盖 SSH 工作台 Motty、音乐播放器听澜、局域网通信工具 GoIM、API 客户端 Reva、Markdown 编辑器墨栈（MarkStack）、文本编辑器 VivaPad、原生 IDE Lithe 和本地AI记忆库MemoDock（记忆坞）。',
  fullSize: '查看原图',
  cases: [
    {
      slug: 'motty',
      name: 'Motty',
      tagline: '原生 SSH 工作台。',
      summary: 'Motty 把终端、SFTP、端口转发、远程桌面和 AI 助手放进同一个原生窗口，没有 Electron 运行时。',
      facts: [
        { label: '基于', value: 'Go · Viva' },
        { label: '许可证', value: 'Apache-2.0' },
        { label: '平台', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: '访问 motty.page', href: 'https://motty.page', primary: true },
        { label: 'GitHub 源码', href: 'https://github.com/t8y2/motty' },
        { label: '下载', href: 'https://github.com/t8y2/motty/releases' },
      ],
      heroAlt: 'Motty 的窗口：文件面板、SSH 终端与 AI 助手并排。',
      heroCaption: 'macOS 上的 Motty，界面为中文。',
      schema: {
        url: 'https://motty.page/',
        applicationCategory: 'DeveloperApplication',
        applicationSubCategory: 'SSH client',
        operatingSystem: 'macOS, Windows, Linux',
        license: 'https://www.apache.org/licenses/LICENSE-2.0',
        codeRepository: 'https://github.com/t8y2/motty',
        downloadUrl: 'https://github.com/t8y2/motty/releases',
      },
    },
    {
      slug: 'tinglan',
      name: 'Tinglan',
      tagline: '非官方、实验性的华为音乐客户端。',
      summary: '音乐库、歌单与歌词都在原生窗口里，12 款主题，播放器可以浮在底部。',
      facts: [
        { label: '基于', value: 'Go · Viva' },
        { label: '许可证', value: 'AGPL-3.0-only' },
        { label: '平台', value: 'macOS（Apple 芯片）' },
      ],
      links: [
        { label: 'GitHub 源码', href: 'https://github.com/talongao/tinglan', primary: true },
        { label: 'Issues', href: 'https://github.com/talongao/tinglan/issues' },
      ],
      heroAlt: '听澜的歌词页：左侧是专辑封面，右侧是粤语歌词与音译。',
      heroCaption: 'macOS 上的听澜。封面与歌词权利归各自权利人所有。',
      schema: {
        url: 'https://github.com/talongao/tinglan',
        applicationCategory: 'MultimediaApplication',
        applicationSubCategory: 'Music player',
        operatingSystem: 'macOS',
        license: 'https://www.gnu.org/licenses/agpl-3.0.html',
        codeRepository: 'https://github.com/talongao/tinglan',
      },
    },
    {
      slug: 'goim',
      name: 'GoIM',
      tagline: '局域网里的即时通讯与文件共享。',
      summary: '同一局域网内的设备可直接发现彼此，进行聊天、语音通话、文件与打印机共享，记录留在本地，浏览器也能直接访问分享链接。',
      facts: [
        { label: '基于', value: 'Go · Viva' },
        { label: '许可证', value: 'Apache-2.0' },
        { label: '平台', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: '访问官网', href: 'https://ytltt.cn/goim/', primary: true },
        { label: 'GitHub 源码', href: 'https://github.com/Ezreal-byte/GoIM' },
        { label: '下载', href: 'https://github.com/Ezreal-byte/GoIM/releases' },
      ],
      heroAlt: '暗色外观下的 GoIM 聊天窗口：群聊消息、图片预览、文件传输卡片与右侧聊天文件面板。',
      heroCaption: '深色外观下的 GoIM，界面为中文。',
      schema: {
        url: 'https://ytltt.cn/goim/',
        applicationCategory: 'CommunicationApplication',
        applicationSubCategory: 'LAN messenger',
        operatingSystem: 'macOS, Windows, Linux',
        license: 'https://www.apache.org/licenses/LICENSE-2.0',
        codeRepository: 'https://github.com/Ezreal-byte/GoIM',
        downloadUrl: 'https://github.com/Ezreal-byte/GoIM/releases',
      },
    },
    {
      slug: 'reva',
      name: 'Reva',
      tagline: '免账号的本地桌面 API 客户端。',
      summary: '在同一个原生窗口中调试 HTTP、GraphQL、WebSocket 和 gRPC 请求，集合与环境变量都保存在本地。',
      facts: [
        { label: '基于', value: 'Go · Viva' },
        { label: '许可证', value: 'Apache-2.0' },
        { label: '平台', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'GitHub 源码', href: 'https://github.com/runbrick/Reva', primary: true },
        { label: '下载', href: 'https://github.com/runbrick/Reva/releases' },
      ],
      heroAlt: 'Reva 窗口左侧是请求集合，中间是请求编辑器，右侧是 JSON 响应。',
      heroCaption: 'Windows 上的 Reva，使用中文界面展示 HTTP 请求和 JSON 响应。',
      schema: {
        url: 'https://github.com/runbrick/Reva',
        applicationCategory: 'DeveloperApplication',
        applicationSubCategory: 'API client',
        operatingSystem: 'macOS, Windows, Linux',
        license: 'https://www.apache.org/licenses/LICENSE-2.0',
        codeRepository: 'https://github.com/runbrick/Reva',
        downloadUrl: 'https://github.com/runbrick/Reva/releases',
      },
    },
    {
      slug: 'markstack',
      name: 'MarkStack',
      tagline: '中文优先的 Markdown 长文编辑器。',
      summary: '墨栈在画布上自动调整中英文间距，保留 Markdown 原文。写完可直接导出 PDF、DOCX 或 HTML。',
      facts: [
        { label: '基于', value: 'Go · Viva' },
        { label: '许可证', value: 'Apache-2.0' },
        { label: '平台', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'GitHub 源码', href: markstack.codeRepository, primary: true },
        { label: '下载', href: markstack.downloadUrl },
      ],
      heroAlt: '墨栈左侧的文件列表和章节目录，右侧是带有标签、标题和提示框的中文长文。',
      heroCaption: '墨栈的浅色画布与中文长文目录。',
      schema: markstack,
    },
    {
      slug: 'vivapad',
      name: 'VivaPad',
      tagline: '支持大文件的轻量文本编辑器。',
      summary: '一键格式化粘贴的 JSON，并排比较两份草稿，或将多台服务器的日志合并到同一条时间线上。',
      facts: [
        { label: '基于', value: 'Go · Viva' },
        { label: '许可证', value: 'Apache-2.0' },
        { label: '平台', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: 'GitHub 源码', href: vivapad.codeRepository, primary: true },
        { label: '下载', href: vivapad.downloadUrl },
      ],
      heroAlt: 'VivaPad 在 Go 代码上方打开命令面板，列出格式化、查找和过滤日志行的快捷键。',
      heroCaption: 'VivaPad 的中文命令面板。',
      schema: vivapad,
    },
    {
      slug: 'lithe',
      name: 'Lithe',
      tagline: '轻量、可插拔的原生 IDE。',
      summary: '把原生编辑器、项目树、Git 历史和插件市场放进同一个窗口，内核用 Rust 编写，语言支持按需安装。',
      facts: [
        { label: '基于', value: 'Go · Viva · Rust' },
        { label: '许可证', value: 'Apache-2.0' },
        { label: '平台', value: 'macOS · Windows · Linux' },
      ],
      links: [
        { label: '访问 lithe.top', href: 'https://lithe.top', primary: true },
        { label: 'GitHub 源码', href: lithe.codeRepository },
        { label: '下载', href: lithe.downloadUrl },
      ],
      heroAlt: 'Lithe 的工作台：左侧项目树，中间代码编辑器，底部 Git 历史和右侧的 Agent 面板。',
      heroCaption: 'macOS 上的 Lithe，界面为中文。',
      schema: lithe,
    },
    {
      slug: 'memodock',
      name: 'MemoDock',
      tagline: '换个AI，记忆和对话跟着你走。',
      summary: '记忆坞把散落在不同AI里的对话保存在本机。你可以带上整段对话接着聊，也可以只带走反复交代过的偏好和已经定好的方案。',
      facts: [
        { label: '基于', value: 'Go · Viva' },
        { label: '许可证', value: 'Apache-2.0' },
        { label: '平台', value: 'macOS · Windows' },
      ],
      links: [
        { label: '访问官网', href: memodock.url, primary: true },
        { label: 'GitHub源码', href: memodock.codeRepository },
        { label: '下载', href: memodock.downloadUrl },
      ],
      heroAlt: '记忆坞中间勾选了来自Claude、DeepSeek和Gemini的四条偏好，右侧交接稿标出了每条偏好的出处。',
      heroCaption: 'macOS上的示例项目，四条偏好来自三个AI。',
      schema: memodock,
    },
  ],
};

export const showcase = { zh: chinese, en: english } as const;
export function showcaseText(locale: Locale): ShowcaseText {
  return showcase[locale];
}
