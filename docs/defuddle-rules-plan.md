# 吸收 Defuddle 规则集规划

> 基线：`kepano/defuddle` v0.19.13（commit `aabdc315`，2026-11-20，MIT），来源 https://github.com/kepano/defuddle
> 目标：只补强 go-webfetch 现有 HTML → Markdown 管线的缺口，不替换 readability，不引入 JS 运行时。
> 规则收益与耗时实测见 `docs/defuddle-rule-eval.md`（基于 28 个 golden 页面）。
> 状态：已实施、合入 `main` 并发布为 v0.4.0（实现提交 `91e0531`，发布提交 `c4f7e36`，2026-12-22 推送 origin）。消费方 `D:\pro\websearch-mcpserver` 已升级到 v0.4.0 并合入其 `master`（`7ffe431`），新增 cleanfetch 噪声集成用例。详见第 6 节，规则来源与 MIT 许可见 `THIRD_PARTY_NOTICES.md`。

## 1. 现状与差距

go-webfetch 当前管线（`parse/html.go`）：

```
保护 <pre> 占位 → 预清理（固定噪声标签 + 内联隐藏样式 + 6 个噪声 class token）
→ retainStructure（标题去 class、单链接 div 改 p）
→ anchorStructure → go-readability → CSS 启发式 fallback
→ 回填 <pre> → 补 H1 → 提升表头 → 链接绝对化
→ html-to-markdown（GFM，自定义规则为空）→ 压空行
```

已经做得比 defuddle 更适合本项目的部分：readability 正文判定、代码块占位保护、标题校正、PDF 管线、文件输出。这些不重复造。

主要缺口：

| 缺口 | 现状 |
|---|---|
| 噪声选择器覆盖 | 仅 `sidebar/widget/banner/ad/advert/sponsor/promo` 7 类 token；defuddle 有 166 条精确选择器 + 547 条属性/class 部分匹配模式（539 条字面量、8 条正则） |
| 隐藏元素 | 只看内联 `display:none` / `visibility:hidden`；漏 `opacity:0`、Tailwind `hidden`/`sm:hidden`、`[hidden]`/`aria-hidden` 等 |
| 正文尾部/嵌入式噪声 | readability 提取后仍常带 related posts、newsletter、分享/作者名片、目录、面包屑、标签云、boilerplate |
| HTML 标准化 | 无空元素清理、无多余 `<br>` 压缩、无布局表格拆解、无裸 span 展开、无标题内 permalink 清理、无 `javascript:` 链接展开 |
| 代码块变体 | 已覆盖 `<pre>` 保护，但高亮器行号表格、语言探测、外层 `<code><pre>` 包裹等标准化未系统化 |
| 元数据 | 只有 title/byline/published；没有 schema.org JSON-LD、description/site/language 兜底 |
| 离线回归语料 | 28 个完整页面快照；defuddle 有 251 个按规则类别命名的 fixture |

## 2. 吸收取舍

### 吸收（有直接补强，按优先级）

| # | Defuddle 模块 | 规模 | 补强点 | 落点 |
|---|---|---:|---|---|
| A1 | `removals/selectors.ts` + `constants.ts` 精确选择器 | 166 条 | 补全广告/分享/评论/订阅/导航/弹窗等明确噪声容器；保护规则（`pre/code` 内、表格单元格/行、响应式显示 class、标题只查 class、`aria-hidden` 数学/paywall 例外）一并移植 | 新增 `parse/rules_selectors.go`，接在 `preCleanHTML` |
| A2 | `constants.ts` 部分匹配模式 + `selectors.ts` 匹配算法 | 547 条 | class/data-testid/id 关键词命中；分隔符 id 子串匹配、无分隔符 id 整词匹配，避免 `TheRoleOfThings` 被 `hero` 误伤；539 条字面量用 Aho-Corasick 匹配，4 条 lookaround 模式改显式边界判断 | 同上，分批启用 |
| A3 | `removals/hidden.ts` | 94 行 | `opacity:0`、`[hidden]`、`aria-hidden="true"`、Tailwind `hidden`/`invisible` 及变体；含 math、paywall、响应式 show class 豁免。golden 语料未观察到可见收益，低成本保留 | `preCleanHTML` 的隐藏判定 |
| A4 | `removals/content-patterns.ts` + `content-boundary.ts` | 1326 + 139 行 | 正文内的 related posts、newsletter、author/share widget、目录、面包屑、eyebrow、hero header、TTS 播放器、boilerplate、尾部标签链接 | 新增 `parse/rules_content.go`，在正文提取后、回填前执行 |
| A5 | `standardize.ts` 精选子集 | 1851 行取子集 | 空元素清理、多余 `<br>`、裸 span / data-as span / block span 展开、布局表格拆解、标题 permalink 清理、尾部孤立标题、孤立分隔线、`javascript:` 链接展开、标题包裹链接重排。其中标题 permalink 清理收益最大、成本最低，优先落地 | `parse/standardize.go`，在回填 `<pre>` 后、转 Markdown 前 |
| A6 | `elements/code.ts` 中通用部分 | 524 行 | 行号表格/高亮器包裹归一为 `<pre><code>`、语言 class 探测、`<code><pre>` 非法嵌套修正 | 现有 `protect.go` 前后，先对照 28 个 golden 页面找缺口再移植 |
| A7 | `metadata.ts` 精选子集 | 772 行取子集 | schema.org JSON-LD、占位值过滤、author/published/description/site/language 兜底；golden 标题后缀问题 defuddle 也未解决，暂不吸收标题规则 | `parse/html.go` 元数据提取 + `HTMLResult`/`Output` 字段 |

### 部分吸收（先评估收益）

| # | 模块 | 处理方式 |
|---|---|---|
| B1 | `removals/small-images.ts` | 小图标/跟踪像素清理对 Markdown 有轻微收益；等 A 组稳定后用 golden 页面统计图标残留再决定 |
| B2 | `elements/headings.ts` | permalink 锚点清理并入 A5；其余标题扁平化逻辑与 readability 已有行为重叠 |
| B3 | `elements/footnotes.ts` | 脚注规范化对百科/论文类页面有价值，但 1446 行且依赖自定义编号体系；有明确需求再单独立项 |
| B4 | `elements/callouts.ts` | Obsidian/MkDocs callout 转 blockquote 形式；收益限于特定站点，低优先 |

### 不吸收（冗余或过度）

| 模块 | 原因 |
|---|---|
| `defuddle.ts` 正文定位/评分、`removals/scoring.ts` | 与 go-readability 的正文评分重复；两套评分叠加会互相干扰，回归风险高 |
| `extractors/` 26 个站点专用提取器（Reddit/X/YouTube/GitHub/Conversation 等） | 站点专用、强耦合 DOM 结构，部分依赖外部 API/异步抓取；维护成本远超收益。GitHub blob→raw 已单独处理 |
| `elements/math.*`（727 行 + full 构建） | MathML/LaTeX 转换需要额外 TeX 映射，Markdown 转换器也需配套；当前目标场景收益不足 |
| `standardize.ts` 中 SVG 颜色解析、Tailwind 颜色映射、drop caps | 只影响 HTML 渲染视觉，转 Markdown 后无意义 |
| `metadata.ts` 的 favicon/image/domain | Agent 消费 Markdown 不需要；避免扩大公共 API |
| `fetch.ts`、CLI、浏览器扩展适配 | 与解析规则无关，fetch 层已由 tls-client 覆盖 |

## 3. 实施顺序

每个阶段独立可回滚，完成后跑全量 `go test ./...` 与 28 个 golden 页面，再进入下一阶段。

1. **规则数据层**：把 defuddle 的精确选择器、部分匹配模式、豁免清单转成 Go 数据文件；顶部记录来源版本/commit 与 MIT 归属。新增 `LICENSE-defuddle` 或 `NOTICE` 摘录。字面量模式构建 Aho-Corasick，正则模式单独编译。
2. **A5 标题 permalink 清理**：先做收益最大、成本最低的一项，再进入选择器阶段。
3. **A1/A2/A3 噪声与隐藏元素**：
   - 精确选择器先全量启用，保留 defuddle 的保护判定：`pre/code` 内跳过、有表头结构的表格单元格/行跳过、标题只匹配 class、`hasResponsiveShowClass` 跳过、`data-wf-pre` 祖先跳过。
   - 部分匹配模式按类别分批（广告/分享、导航/页眉页脚、评论/订阅、社交/元数据），每批观察 golden 页面与新增 fixture 的误删率。
   - 隐藏元素补 `opacity:0`、`[hidden]`、`aria-hidden="true"`（数学与 paywall 例外）、Tailwind hidden 变体；`display:none` 中已有 math 豁免需补齐。
4. **A4 正文内容模式清理**：先移植 `content-boundary.ts`（定位正文起点，区分正文前/正文后），再按类别移植：
   - 尾部 related/推荐/标签链接、newsletter、author/share widget、社交计数；
   - 正文前面包屑、eyebrow、促销横幅、hero header；
   - 目录列表（同页锚点占比 ≥ 80%）、TTS 播放器、boilerplate 固定文案；
   - 按标题匹配的 related 段落规则，覆盖 `github-blog` 这类由 defuddle 评分规则处理的情况。
   - 只作用于提取后的正文节点，且每个删除分支保留保护条件（含标题/内容元素不删、有后续正文段落不删）。
5. **A5 其余 HTML 标准化子集**：按对 Markdown 输出的影响排序——空元素与空行、多余 `<br>`、裸 span / data-as / block span 展开、布局表格拆解、`javascript:` 链接、标题包裹链接重排。接入位置在 `restorePreBlocks` 之后、`converter.ConvertString` 之前；所有改动避开 `p[data-wf-pre]` 占位与已回填的 `<pre>`。
6. **A6 代码块标准化**：先对比 defuddle `tests/fixtures/codeblocks--*`（15 个）与现有 `codeblock_test.go` / golden 样本，只补我们确实丢失或畸形输出的形状（行号表格、外层 `<code><pre>`、高亮器 class 语言探测）。
7. **A7 元数据**：JSON-LD 解析 + 占位值过滤 + author/published/description/site/language 兜底；字段只在确有消费方时加到 `HTMLResult`/`Output`/`FetchResult`。

## 4. 测试与验收

- **离线语料**：从 defuddle `tests/fixtures/` 选取与吸收范围相关的类别——`selectors`、`hidden`、`content-patterns`、`related`、`thin-section-*`、`standardize`、`table-layout`、`headings`、`codeblocks`、`metadata`、`general`、`issues`——复制到 `parse/testdata/defuddle/`，保留原文件头 URL 注释，并在 `README` 标注来源版本与 MIT 许可。
- **断言方式**：defuddle 的 `tests/expected/*.md` 是其完整管线的产物，与 go-webfetch 输出格式不同，不做逐字节比对。改为契约断言：应删除文本不出现、应保留的正文/代码/表格存在、标题与元数据正确。
- **回归门槛**：现有 `TestGoldenPages`、`codeblock_test.go`、`structure_retention_test.go`、`title_test.go` 全部通过；记录各 golden 页面 Markdown 行数/字符数变化，异常波动逐页核对。
- **消费方回归**：主要消费方为 `D:\pro\websearch-mcpserver` 的 `cleanfetch`；规则落地后把 golden 输出交给其 `pkg/fetch.AssessContent` 校验，确认不新增 `LowQuality`，并在该仓库补一条含目录/related 噪声的集成用例。
- **误删检查**：每个新规则组至少有一条“不得删除”的反例测试（如代码块内的 `ad`/`share` 文本、带表头的表格、`has-sidebar` 布局类、正文内联的 `related-claim` id）。

## 5. 移植约束

- 规则只做静态数据与纯 Go DOM 操作，不引入 Node/TS 构建链。
- 所有规则文件标注 defuddle 版本与 commit；MIT 许可文本随仓库保留。
- 不改变 `ProcessHTML` 公共签名；新增行为默认开启，若某条规则在 golden 语料出现回归则单独回退该规则组。
- `parse/router.go` 的 PDF/Markdown/JSON 分支不受影响；只在 HTML 管线内改动。

## 6. 实施记录（2026-12-22）

规则来源：https://github.com/kepano/defuddle（v0.19.13，commit `aabdc3156a69a45a14fce20b9e4d6c6f571dfb0d`，MIT）。许可与文件映射见根目录 `THIRD_PARTY_NOTICES.md`。

已落地：

- **规则数据层**：`parse/rules_data.go` 由 defuddle `src/constants.ts` 生成，含 166 条精确选择器、547 条部分匹配（539 条字面量 + 8 条正则）、隐藏元素选择器、脚注列表选择器、内联元素清单、测试属性与响应式显示正则。
- **A3/A1/A2**：`parse/rules_selectors.go` 在 `preCleanHTML` 内执行隐藏扫描、精确选择器与部分匹配。部分匹配用 Aho-Corasick 匹配 539 条字面量，4 条 lookaround 模式改为显式边界判断，4 条普通正则单独编译；保留 `pre/code` 与代码块占位祖先、表头表格行列、脚注列表、标题锚点、响应式显示 class、undelimited id 整词匹配、inline 元素 id、level section id 等保护，并过滤 `grid-cols-*` 等布局工具类。
- **A4 + B2**：`parse/rules_content.go` 在代码块回填后、标题注入前执行正文内容模式清理（目录、related/CTA/author 标题段落、尾部署名/分享/订阅/外链列表、boilerplate、元数据列表/日期/byline、面包屑、卡片网格、尾部孤立标题），并移除标题 permalink 锚点、扁平化标题内容（保留 math 与脚注引用）。在 defuddle 基础上补充了 `Author` 标题识别，用于清掉 ms-devblogs 一类无 class 的作者简介块。
- **A5 其余子集、A6、A7 保持后置**：空元素/多余 `<br>`、裸 span、布局表格、代码块标准化、元数据 JSON-LD 未在本轮启用；small-images、math、footnotes、callouts、站点 extractor、评分规则继续不吸收。

验证：

- 新增 `parse/defuddle_rules_test.go`：选择器/隐藏/标题/内容模式的单测与反例护栏，以及 13 个 golden 页面的噪声契约断言。
- `go test ./parse/ ./fetch/ ./guard/ ./store/ -count=1` 全部通过；`TestGoldenPages` 的 pre 数量、表头提升、标题与代码标记不变。根目录 `TestFetch_Integration_V2EX` 因外部站点返回 HTTP 403 失败，与本次改动无关。
- 消费方回归：把 28 个 golden 页面的 Markdown 交给 `D:\pro\websearch-mcpserver` 的 `pkg/fetch.HasPageBody` 与 `pkg/fetch.AssessContent`，28/28 通过，无新增 `LowQuality`。
- 耗时（本机 Windows，5 次取最小）：gitlab-docs-ci-yaml 1.07s（基线约 1.01s，+约 6%）；kubernetes-node-swap 约 47ms；juejin-performance 约 286ms（基线约 242ms，+约 18%）。

提交与发布（2026-12-22）：

- 分支 `plan/defuddle-rules`：`c0033d0` 规划、`7c0d77b` 收益/耗时评估、`91e0531` 规则实现、`c4f7e36` 文档状态更新；已推送 origin。
- 已快进合入 `main`（`bf54984..c4f7e36`）并推送 origin。
- 发布标签 `v0.4.0`（annotated tag，指向 `c4f7e36`，位于 `main` 上），已推送 origin；沿用仓库既有做法以标签发布，未创建 GitHub Release。
- 消费方 `D:\pro\websearch-mcpserver` 已把 `github.com/daidaiJ/go-webfetch` 升级到 `v0.4.0`，提交 `7ffe431` 已推送到其 `master`；新增 `pkg/fetch/webfetch/cleanfetch_noise_test.go`：用含目录/related/newsletter/author 噪声的 HTML 验证清理后不触发 `HasPageBody`/`AssessContent` 回退且行数低于 inline 阈值。
