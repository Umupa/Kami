<p align="center">
  <img src="resources/icon.png" width="128" alt="Kami 的图标：浅色底上的黑色小狐">
</p>

<h1 align="center">Kami</h1>

<p align="center">100% Go · GPU 实时绘制 · 流畅体验</p>

<h3 align="center">一个快捷键，把手头的文字交给你的大模型。</h3>

<p align="center">
  <a href="https://umupa.github.io/Kami/">官网与交互演示</a>
  &nbsp;·&nbsp;
  <a href="https://github.com/Umupa/Kami/releases/latest"><b>下载 Kami</b></a>
  &nbsp;·&nbsp;
  <code>brew install --cask umupa/kami/kami</code>
</p>

<p align="center">需要 macOS 15.2 或更新版本<br>根据「关于本机」选择 Apple 芯片或 Intel 版，把 Kami 拖入「应用程序」后打开。<br>Kami 使用自签名，未经 Apple 公证。若首次遇到拦截弹窗，请先点「完成」或「取消」保留 Kami（不要点「移到废纸篓」），仅在信任官方来源时，前往「系统设置 → 隐私与安全性」点「仍要打开」。</p>

## 第一次使用

打开 Kami，点击菜单栏小狐或按 ⌥空格。在「接入模型」里选择一种方式。

- **API Key**　选择 DeepSeek、OpenAI、Anthropic 或 OpenRouter，填写密钥和模型 ID。也可以选择「自定义 OpenAI 兼容服务」，粘贴基础地址或完整请求地址，核对实际发送地址。
- **本机模型**　启动 Ollama 或 LM Studio 并加载模型，然后在 Kami 中选择它。
- **已有订阅**　ChatGPT 和 Claude 的订阅通常不含 API 额度。可选择单独计费的 API，或检查自己有权使用的本机网关。
- **交给 Agent**　复制配置提示词，交给 Claude Code 或 Codex。密钥在本机填写。

点「测试并使用」会向所选服务发送 `hello`，可能计费。连接成功后输入原文，按回车翻译。按 ⌘, 可以更换模型。手动输入、粘贴和写笔记都无需授权。需要双击 ⌥ 带入选区或按 ⌥S 截图时，从小狐菜单打开「权限」。

## 功能

<table>
  <tr>
    <td width="33%" valign="top">
      <h3>划词翻译</h3>
      <p>双击 ⌥ 翻译选中文字，支持追问。</p>
      <img src="docs/media/translate.gif" width="240" alt="划词翻译演示">
    </td>
    <td width="33%" valign="top">
      <h3>润色整理</h3>
      <p>润色文字，整理标题、列表和表格。</p>
      <img src="docs/media/improve.gif" width="240" alt="润色整理演示">
    </td>
    <td width="33%" valign="top">
      <h3>随时问答</h3>
      <p>⌥Space 打开面板，随时提问。</p>
      <img src="docs/media/chat.gif" width="240" alt="随时问答演示">
    </td>
  </tr>
  <tr>
    <td width="33%" valign="top">
      <h3>随手记</h3>
      <p>多条笔记，停下就自动保存成 Markdown。</p>
      <img src="docs/media/notes.gif" width="240" alt="随手记演示">
    </td>
    <td width="33%" valign="top">
      <h3>截屏翻译</h3>
      <p>⌥S 框选界面、字幕或图片，识别并翻译。</p>
      <img src="docs/media/capture.gif" width="240" alt="截屏翻译演示">
    </td>
    <td width="33%" valign="top">
      <h3>内置主题</h3>
      <p>18 套配色，<code>/theme</code> 边选边预览。</p>
      <img src="docs/media/themes.gif" width="240" alt="内置主题演示">
    </td>
  </tr>
  <tr>
    <td width="33%" valign="top">
      <h3>自定义模式</h3>
      <p>用 <code>/operator</code> 添加自己的模式。</p>
      <img src="docs/media/custom-mode.gif" width="240" alt="自定义模式演示">
    </td>
    <td width="33%" valign="top">
      <h3>自定义配色</h3>
      <p>基于内置主题调整颜色，⌘Z 随时撤销。</p>
      <img src="docs/media/custom-theme.gif" width="240" alt="自定义配色演示">
    </td>
    <td width="33%" valign="top">
      <h3>接入模型</h3>
      <p>按 ⌥空格或点菜单栏小狐。粘贴 API Key、发现本机服务、检查授权网关或交给 Agent。试连成功后即可使用，授权按需开启。</p>
      <img src="docs/media/agent.png" width="240" alt="接入模型演示">
    </td>
  </tr>
</table>

<p align="center">
  <sub>Kami 是日语里的「纸」。 · <a href="https://github.com/Umupa/Kami/blob/main/CHANGELOG.md">更新记录</a> · <a href="LICENSE">Apache-2.0</a></sub>
  <br>
  <sub>灵感来自 <a href="https://cida.xuanwo.io/">辞达</a>，用 <a href="https://github.com/egoist/mygo">MyGo</a> 构建。</sub>
</p>
