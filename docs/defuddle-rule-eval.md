# Defuddle 规则收益与成本评估

> 语料：`parse/testdata/pages/` 全部 28 个 golden 页面
> 对照基线：`kepano/defuddle` v0.19.13（commit `aabdc315`，MIT）
> 主要消费方：`D:\pro\websearch-mcpserver` 的 `cleanfetch` 工具（`master` 已升级到 go-webfetch v0.4.0）
> 本机环境：Windows，Go 1.27.1，Node 24.14，defuddle/node + linkedom
> 结论先行：收益最明确且成本最低的是标题 permalink 锚点清理、精确选择器、部分匹配选择器（需用字面量多模式匹配实现）和正文内容模式清理中的目录/related/作者分享块；隐藏元素、元数据、small-images 在当前语料没有可见收益；评分、站点提取器、数学、脚注不吸收。

## 1. 评估方法

1. 用 defuddle/node 对 28 个 golden 页面跑 `debug + profile`（关闭网络、关闭异步 extractor），收集每页的 `debug.removals`（共 7819 次删除）和各阶段耗时。
2. 用当前 `parse.ProcessHTML` 跑同一批页面，得到当前 Markdown 输出与耗时（28 页合计约 2396ms）。
3. 把 defuddle 删除的节点文本与当前 Markdown 比对，人工剔除“同名文本出现在代码示例/标题”等误报，确认真实残留噪声。
4. 用 Go 原型在同样 28 页上测候选规则组的增量耗时：goquery 解析基线、cascadia 精确选择器组、Aho-Corasick 字面量 + 正则部分匹配、隐藏元素扫描；每项取 5 次中位数。

注意：defuddle 的正文容器选择与 go-readability 不同，文本比对只能作为线索；下表收益列只记录人工确认的残留。

## 2. 选定的典型 golden case

| 场景 | 代表页面 | 当前输出中的实际问题 | 对应规则 |
|---|---|---|---|
| 文档站标题 permalink 锚点 | `docusaurus-code-blocks`、`mdn-array-map`、`github-docs-actions-go`、`hashnode-git-reflog`、`colobu-jev-compatibility`、`kubernetes-node-swap` | 6 页共 70 个标题里带 `[Direct link to ...](#...)` / `[Copy link to this section](#...)` / `[Try it](#try_it)` 等锚点链接 | `elements/headings.ts` 的 `removePermalinkAnchors` + `standardizeHeadings` |
| 目录重复 | `freecodecamp-shadcn-dark-mode`、`segmentfault-jianying` | 输出包含 `## Table of Contents` 及整段同页锚点列表；segmentfault 保留 `02. [项目结构](#项目结构)` 等目录 | `content-patterns.ts` 的 table of contents 规则 |
| 正文尾部/嵌入式噪声 | `github-blog-agent-skills`、`jetbrains-kmp-toolchain`、`ms-devblogs-document-extraction`、`webdev-web-platform-jun-2026`、`cloudflare-nginx` | `## Related posts`、`#### Subscribe to Kotlin Blog updates`、`## Discover more`、作者简介、`Published: June 30, 2026`、页尾 `Cloudflare Radar` 链接 | 精确选择器 + 部分选择器 + 内容模式 |
| 大 DOM / 代码块性能护栏 | `gitlab-docs-ci-yaml`（185 个 `<pre>`）、`juejin-performance`（103 个 `<pre>`）、`kubernetes-node-swap` | 当前解析分别约 1012ms / 242ms / 70ms；用于约束新增规则的耗时上限 | 全部选择器规则 |
| 隐藏元素 | `segmentfault-jianying` | 页面有 `display:none` 的 mermaid 源码；当前输出已有 11 个 mermaid 代码块，未确认存在重复泄漏 | `removals/hidden.ts` |
| 标题后缀 | `zhangxinxu-pointer-capture`、`rust-blog-1-100`、`webdev-web-platform-jun-2026` | 当前标题保留站点后缀；defuddle 输出同样保留，吸收其标题规则没有增量收益 | `metadata.ts` 标题规则 |

## 3. 规则收益与耗时

Go 原型耗时（28 页合计 / 单页平均 / 单页最大）：

| 规则组 | 实测收益（golden 语料） | Go 增量耗时 | 结论 |
|---|---|---|---|
| 标题 permalink 锚点清理 | 6 页 70 个标题带锚点链接，是当前输出最明显的噪声；defuddle `standardizeHeadings` 仅 16ms（JS，28 页合计） | 预计 < 5ms/页，无需新增遍历 | **优先吸收** |
| 精确选择器（166 条，全部可被 cascadia 编译，含 3 条 `:has`） | 命中 `Cloudflare Radar` 页尾、`ms-devblogs` 作者简介、`github-blog` 作者头像/简介等；defuddle 在 28 页共执行 4642 次精确删除 | 254.5ms / 9.1ms / 70.4ms（最大为 gitlab） | **吸收**；并入现有 `preCleanHTML` DOM，避免重复解析；保留 defuddle 的 `pre/code`、表格单元格、标题 class、响应式显示 class 保护 |
| 部分匹配选择器（547 条：539 条纯字面量、8 条正则；4 条含 lookaround 无法直接进 Go regexp） | 命中 `Cloudflare Radar`（`footer`）、JetBrains 订阅块（`subscription-`）、`webdev` 的 `Published:`（`pubdate`）、`github-blog` 作者简介（`author-bio`） | 字面量用 Aho-Corasick + 4 条正则：156.7ms / 5.6ms / 39.5ms（最大为 kubernetes）；若直接拼成一条 Go 正则：3510ms / 最大 1018ms | **吸收，但必须用字面量多模式匹配**；4 条 lookaround 模式改成显式边界判断或单独跳过 |
| 隐藏元素检测 | 未确认真实泄漏；segmentfault 的 `display:none` 命中是隐藏的 mermaid 副本，当前输出无重复 | 16.9ms / 0.6ms / 5ms | **低成本可加，低优先**；保持 math/paywall/响应式显示 class 豁免 |
| 内容模式清理（目录、related、newsletter、作者/分享块、boilerplate、尾部元数据） | `freecodecamp` 目录标题+列表、`segmentfault` 目录、`jetbrains` 的 `Discover more`；`github-blog` 的 `Related posts` 在 defuddle 中由评分规则删除，需要补一个按标题匹配的 related 段落规则 | defuddle JS 合计 1964ms，其中 gitlab 单页 1311ms，其余 27 页合计 653ms；Go 实现只扫描提取后的正文，预计远低于此，需实现后实测 | **吸收精选类别**；目录、related 段落、作者/分享块、尾部元数据、boilerplate；不移植整套评分 |
| 其他 HTML 标准化（空元素、多余 `<br>`、裸 span、布局表格、`javascript:` 链接） | golden 输出未观察到明显残留（标题锚点除外） | defuddle JS `standardizeContent` 合计 1282ms，gitlab 单页 538ms | **后置**；先做空元素/多余 `<br>`/裸 span，布局表格按需 |
| small-images | 未观察到影响 Markdown 的残留 | defuddle JS 46ms（28 页合计） | 暂不吸收 |
| 正文评分 `removals/scoring.ts` | 能删 `github-blog` 的 `Related posts` 和 JetBrains 顶部站点信息，但同样的事可由精确选择器/内容模式定向完成；与 readability 评分重叠 | defuddle JS 322ms（28 页合计） | **不吸收**；用定向内容模式替代 |
| 元数据 JSON-LD / 标题清洗 | golden 标题后缀问题 defuddle 也未解决；author/published 当前输出未见缺失 | 未测（收益不足） | **暂不吸收**；有明确消费方再加 |
| 站点 extractors、math、footnotes、SVG/Tailwind、callouts | 28 个 golden 页面无对应收益 | — | **不吸收** |

### 耗时占比

- 当前 28 页 `ProcessHTML` 合计约 2396ms。
- 新增精确 + 部分匹配 + 隐藏扫描合计约 428ms，约占当前总耗时的 18%；典型页面增量约 10–20ms。
- 最大页面 gitlab：当前约 1012ms，精确选择器 +70ms、部分匹配 +17ms、隐藏 +5ms，增量约 9%。
- 部分匹配若采用整条正则，kubernetes 单页会额外增加约 1s；采用字面量 Aho-Corasick 后降到约 40ms，这是能否吸收该规则组的关键实现约束。

## 4. 消费方适配：websearch-mcpserver / cleanfetch

`websearch-mcpserver` 已升级到 go-webfetch v0.4.0，主要在 `cleanfetch` 中调用（`pkg/fetch/webfetch/webfetch.go`）：

- 抓取顺序：GitHub / StackExchange / Wikipedia / arXiv 站点特判 → 远端抓取链（按配置）→ 本地 go-webfetch → Jina Reader 回退。
- 本地 inline 结果要过 `HasPageBody` 与 `pkg/fetch/quality.go` 的 `AssessContent`；判定 `nav_only` / `bot_check` 时返回 `LowQualityError`，`cleanfetch` 会尝试回退 Jina，未配置代理时直接报失败。
- 默认 `max_inline_lines=100`，超过即写文件并让 agent 用 `result_ref` 分段读；批量抓取最多 5 个 URL 并发，共享总预算（默认 20s）与单 URL 预算（默认 30s）。
- 工具响应里的标题、作者、发布时间由 `formatWebFetchResult` 补在头部；落盘文件和 `result_ref` 正文就是 go-webfetch 输出的 Markdown。

据此调整优先级与验收：

1. **目录/related/页尾链接清理的收益比通用场景更高**：这些块会抬高 `LinkTextShare`，短页面可能被 `AssessContent` 判成 `nav_only` 而触发不必要的 Jina 回退；同时会推高行数，让本可 inline 返回的页面跨过 100 行阈值，增加一次 `result_ref` 读取往返。
2. **标题 permalink 锚点清理要显式做**：`AssessContent` 的 `countLinks` 会跳过 `#...` 同页锚点，质量门控不会拦截这类噪声，但它们直接进入落盘文件和 `result_ref` 正文，影响 agent 阅读。
3. **元数据优先级降低**：消费方只用到 `Title`、`Byline`、`PublishedTime`（`articleMetaLine`）；JSON-LD 兜底可在作者/时间缺失时补全，但收益低于噪声清理。标题清洗在 golden 语料上无增量收益。
4. **站点提取器继续不吸收**：GitHub、StackExchange、Wikipedia、arXiv 已由 `sitefetch` 专用接口覆盖，defuddle 对应 extractor 重复；X Article golden case 的通用问题（标题 class、单链接块、H1/表头）已在 v0.3.0–v0.3.2 处理，X 专用标题规则只在后续支持本地 HTML 入口时再评估。
5. **性能预算充足**：cleanfetch 的耗时主要在 HTTP/HEAD/回退链；新增规则典型页面 +10–20ms，gitlab 最大页面 +9%，在 5 并发和 20s/30s 预算内可接受。仍需坚持 Aho-Corasick 字面量匹配，避免 kubernetes 类页面 +1s。
6. **联调验收**：规则落地后把 golden 页面输出交给 `pkg/fetch.AssessContent` 回归，确认没有新增 `LowQuality`；在 websearch-mcpserver 侧补一条含目录/related 块的 `cleanfetch` 集成用例，断言输出不再触发回退且行数下降。依赖已从 v0.3.2 升级到 v0.4.0，公共 API 无需变更。

## 5. 对测试用例的落地建议

用现有 golden 页面做契约断言，不新增网络依赖：

1. `docusaurus-code-blocks`、`mdn-array-map`、`github-docs-actions-go`、`hashnode-git-reflog`、`colobu-jev-compatibility`、`kubernetes-node-swap`：Markdown 标题行中不出现指向 `#...` 的锚点链接，正文标题文本保留。
2. `freecodecamp-shadcn-dark-mode`、`segmentfault-jianying`：不出现 `Table of Contents` 标题和整段同页锚点目录；正文小节标题仍存在。
3. `cloudflare-nginx`：不出现页尾 `Cloudflare Radar` 链接列表；`ms-devblogs-document-extraction`、`github-blog-agent-skills`：不出现作者简介；`webdev-web-platform-jun-2026`：不出现 `Published: June 30, 2026`；`jetbrains-kmp-toolchain`：不出现 `Subscribe to Kotlin Blog updates` 与 `Discover more`。
4. 反例护栏：代码块中的 `ad`/`share`/`footer` 字样、`has-sidebar` 等布局 class、带表头表格的行列、`data-wf-pre` 占位及其祖先不得被新规则删除。
5. 性能护栏：gitlab、kubernetes、juejin 三页的解析耗时相对当前基线增幅分别控制在约 10% / 80ms / 20% 以内（以本机测量为参考，测试中用宽松阈值防抖动）。
6. 既有 `TestGoldenPages` 的 `pre` 数量、代码标记、标题片段、表头提升数保持不变。

## 6. 实施结果（2026-12-22）

- 已实施并合入当前分支：精确选择器、部分匹配（Aho-Corasick + 4 条显式边界判断 + 4 条普通正则）、隐藏元素、正文内容模式、标题 permalink 锚点清理与标题扁平化、尾部孤立标题清理；规则来源均为 https://github.com/kepano/defuddle（v0.19.13，commit `aabdc315`，MIT）。
- golden 噪声回归：6 页标题锚点全部清除；freecodecamp/segmentfault 目录清除；github-blog related 与作者简介、ms-devblogs 作者简介、webdev `Published: June 30, 2026`、jetbrains 订阅块与 `Discover more`、cloudflare 页尾链接列表均不再出现；正文中提及 Cloudflare Radar 的句子保留。
- 耗时：gitlab-docs-ci-yaml 1.07s（约 +6%），kubernetes-node-swap 约 47ms，juejin-performance 约 286ms（约 +18%）。
- 消费方门控：28 个 golden 页面输出经 `websearch-mcpserver/pkg/fetch.AssessContent` 与 `HasPageBody` 校验，全部通过，无新增 `LowQuality`。
- 发布状态：实现提交 `91e0531` 与文档提交 `c4f7e36` 已快进合入 `main` 并推送 origin，发布标签 `v0.4.0` 指向 `c4f7e36`；沿用仓库既有做法以标签发布，未创建 GitHub Release。
- 消费方升级：`websearch-mcpserver` 已升级到 `v0.4.0`，提交 `7ffe431` 已推送到其 `master`；新增 `pkg/fetch/webfetch/cleanfetch_noise_test.go` 覆盖目录/related/newsletter/author 噪声清理、质量门控通过与 inline 行数下降。
