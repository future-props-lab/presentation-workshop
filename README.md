<div align="center">

# 演示工坊

**把想法，排成值得分享的演示。**

<sub>Presentation Workshop · Future Props Lab</sub>

<p>
  <a href="#quick-start">快速开始</a> ·
  <a href="#showcase">功能展示</a> ·
  <a href="#documentation">使用文档</a> ·
  <a href="#ecosystem">更多工坊</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/cover-dark.webp" />
  <img src="docs/images/readme/cover.webp" alt="演示工坊首页：标题、操作入口与演示项目（已脱敏）" width="100%" />
</picture>

</div>

用原生文字、图片、形状、图表与连线组织内容，从第一张草稿到完整文稿都能继续编辑。准备好之后，直接放映，或导出 PPTX 继续打磨。

## 创作亮点

| 能力 | 你可以做什么 |
| --- | --- |
| **原生编辑** | 文字、图片、形状与图层保持可编辑。 |
| **信息表达** | 图表、表格、公式与自由连线。 |
| **模板与素材** | 从模板出发，组织自己的文稿与素材。 |
| **放映与导出** | 放映预览，导出 PPTX、JSON 和 FPLPPT。 |

**使用流程**：新建或导入文稿 → 选择模板与素材 → 编辑页面和元素 → 放映检查 → 导出 PPTX。

<a id="showcase"></a>

## 看看实际工作界面

### 每一页，都能继续改

在画布上编辑文字、图片与形状，配合页面缩略图、元素属性和图层，让内容与版式一起成形。

<a href="docs/images/readme/editor.webp"><img src="docs/images/readme/editor.webp" alt="演示工坊：每一页，都能继续改" width="100%" /></a>

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>把复杂内容，排出清楚的层次</strong><br /><br />
      <a href="docs/images/readme/layout.webp"><img src="docs/images/readme/layout.webp" alt="把复杂内容，排出清楚的层次" width="100%" /></a>
      <p>用原生元素自由组合卡片、步骤与关系；需要修改时，继续调整各个元素。</p>
    </td>
    <td width="50%" valign="top">
      <strong>数据与观点，一起讲清楚</strong><br /><br />
      <a href="docs/images/readme/chart.webp"><img src="docs/images/readme/chart.webp" alt="数据与观点，一起讲清楚" width="100%" /></a>
      <p>在演示文稿里使用图表呈现数据，让变化、对比与进展更容易理解。</p>
    </td>
  </tr>
</table>

### 把编辑中的想法，带到分享现场

放映检查完整页面与阅读节奏；也可导出 PPTX、JSON 或 FPLPPT，继续编辑与复用。

<a href="docs/images/readme/present.webp"><img src="docs/images/readme/present.webp" alt="演示工坊：把编辑中的想法，带到分享现场" width="100%" /></a>

配图来自公开演示项目「海风书屋」。封面为已脱敏的实际首页，功能图为实际界面；模型能力需配置对应服务。

<a id="quick-start"></a>

## 开始你的第一次创作

准备 Git、Python 3.11+、Node.js 22.12+、pnpm、uv 和 FFmpeg/ffprobe，然后执行：

```sh
git clone https://github.com/future-props-lab/presentation-workshop.git
cd presentation-workshop
pnpm run setup --desktop
pnpm --dir desktop start
```

安装脚本会按 `fpl-core.lock.json` 获取固定版本的公共 Core，并准备依赖和界面，无需手动克隆 Core。桌面入口将公共能力内嵌运行。当前桌面支持范围、构建说明与验收状态见[桌面文档](docs/desktop.md)。

<a id="documentation"></a>

## 使用与开发文档

| 入口 | 内容 |
| --- | --- |
| [使用、运行与维护](docs/usage-and-maintenance.md) | 源码安装、兼容服务、账号、存储、迁移与恢复 |
| [桌面开发与构建](docs/desktop.md) | 桌面运行、支持范围与当前交付状态 |
| [DSH 插件接入](docs/PLUGIN.zh.md) | 通过 DeepSeek Harness 连接与使用 |
| [验证记录](.agent-workbench/verification/README.md) | 已验证能力与实际验收边界 |
| [展示素材说明](docs/readme-media.md) | 封面来源、示例内容和功能图对应关系 |


<a id="ecosystem"></a>

## 让创作继续

[视觉创作工坊](https://github.com/future-props-lab/visual-workshop) · [视频剪辑工坊](https://github.com/future-props-lab/video-editor) · [思绪工坊](https://github.com/future-props-lab/thought-workshop) · [Galgame 工坊](https://github.com/future-props-lab/galgame-workshop) · [录音标注工坊](https://github.com/future-props-lab/audio-annotation)

公共能力：[FPL Core](https://github.com/future-props-lab/fpl-core) · 整套项目：[未来道具研究所](https://github.com/future-props-lab/fpl-workspace)


目录与文件归档说明见[目录导航](.agent-workbench/structure.md)。
