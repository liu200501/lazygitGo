# Contributing / 参与贡献

[English](#english) · [中文](#中文)

## English

Thank you for helping. English and Chinese are both welcome.

### Problems and ideas

- Search for the same issue first. If there is one, add your case to it.
- Keep each issue to one subject.
- Say what happened, how to reproduce it, the app version and your system. With only a title, we often have to guess.
- Remove private details, such as repository addresses and tokens, from logs and screenshots.

### Pull requests

- Send **small fixes** right away. For **a new feature or a larger change**, open an issue first, so that no work is wasted.
- Keep each pull request to one subject. Say what changes and how you tested it. Add a screenshot if the interface changes.
- With a fix, add a test that would have caught the problem where you can.
- Run `make check` and `make test` first (`.\make.cmd check test` on Windows). `make test` covers the packages you changed. Pull requests are not tested automatically, so for a larger change run `make full-test` too. The full suite runs before each release.
- Speed matters: the interface must never wait for Git, the disk or the network. If a change could slow something down, add timings from before and after.

### Interface text

Write it in English in the code, and translate it in `internal/app/i18n` into Simplified and Traditional Chinese, Japanese, Spanish, French and Korean. Tests may fail when a translation is missing. For a language you do not know, say so in the pull request and we will add it.

To build the app, see the [README](README.md#build-from-source). What you contribute is released under the project's [MIT License](LICENSE).

## 中文

谢谢你愿意帮忙。英文或中文都可以。

### 反馈问题和建议

- 先搜一下有没有相同的 issue，有的话在下面补充你的情况。
- 一个 issue 只说一件事。
- 写清楚发生了什么、怎么复现、应用版本和系统。只有标题的话，我们往往只能猜。
- 贴日志和截图前，请去掉仓库地址、令牌等私人信息。

### 提交 PR

- **小修复**直接提 PR。**新功能或较大的改动**请先开 issue 商量，免得白做。
- 一个 PR 只做一件事，写清改了什么、怎么测的。界面改动请附截图。
- 修复问题时，尽量加一个能发现这个问题的测试。
- 提交前运行 `make check` 和 `make test`（Windows 用 `.\make.cmd check test`）。`make test` 只测你改过的包。PR 不会自动运行测试，较大的改动请再运行 `make full-test`。每次发布前都会跑完整测试。
- 性能很重要：不要让界面等待 Git、磁盘或网络。可能变慢的改动，请附上改动前后的耗时。

### 界面文字

代码里写英文，再通过 `internal/app/i18n` 翻译成简体中文、繁体中文、日语、西班牙语、法语和韩语，缺少翻译时测试可能不通过。不会的语言在 PR 里说明，我们来补。

编译方法见 [README](README.md#build-from-source)。你贡献的代码以本项目的 [MIT 许可证](LICENSE)发布。
