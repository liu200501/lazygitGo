# Contributing / 参与贡献

[English](#english) · [中文](#中文)

## English

Thank you for your interest in lazygitGo! Every report, idea and pull request is appreciated. English and Chinese are both welcome.

### Problems and ideas

- Please search for the same issue first. If there is one, you are welcome to add your case to it.
- Please keep each issue to one subject.
- Please say what happened, how to reproduce it, the app version and your system. These details help us find the cause much sooner.
- Please remove private details, such as repository addresses and tokens, from logs and screenshots.

### Pull requests

- **Small fixes** are welcome right away. For **a new feature or a larger change**, please open an issue first so we can agree on the direction.
- Please keep each pull request to one subject, and say what changes and how you tested it. A screenshot helps if the interface changes.
- With a fix, please add a test that would have caught the problem, if you can.
- Please run `make check` and `make test` first (`.\make.cmd check test` on Windows). `make test` covers the packages you changed. Pull requests are not tested automatically, so for a larger change please run `make full-test` too. The full suite runs before each release.
- Speed matters to us: the interface should never wait for Git, the disk or the network. If a change could slow something down, please add timings from before and after.

### Interface text

Please write it in English in the code, and translate it in `internal/app/i18n` into Simplified and Traditional Chinese, Japanese, Spanish, French and Korean. Tests may fail when a translation is missing. For a language you do not know, just say so in the pull request, and we will gladly add it.

To build the app, see the [README](README.md#build-from-source). What you contribute is released under the project's [MIT License](LICENSE).

## 中文

感谢你关注 lazygitGo！无论是反馈问题、提出建议还是提交 PR，我们都非常欢迎。英文和中文均可。

### 反馈问题与建议

- 提交前请先搜索是否已有相同的 issue。如果有，欢迎在其中补充你遇到的情况。
- 每个 issue 请只讨论一个问题。
- 请说明具体现象、复现步骤、应用版本和操作系统。这些信息能帮助我们更快找到原因。
- 上传日志和截图前，请删除仓库地址、令牌等隐私信息。

### 提交 PR

- **小型修复**欢迎直接提交 PR。**新功能或较大的改动**请先提交 issue，我们一起确认方向后再开始开发。
- 每个 PR 请只处理一件事，并说明改动内容和测试方法。涉及界面的改动请附上截图。
- 修复缺陷时，请尽量补充能够复现该问题的测试。
- 提交前请运行 `make check` 和 `make test`（Windows 使用 `.\make.cmd check test`）。`make test` 只测试改动过的包。PR 不会自动运行测试，较大的改动请再运行 `make full-test`。每次发布前，我们都会运行完整测试。
- 我们非常重视性能：界面不应等待 Git、磁盘或网络操作。如果改动可能影响速度，请附上改动前后的耗时对比。

### 界面文案

请在代码中使用英文编写界面文案，并在 `internal/app/i18n` 中提供简体中文、繁体中文、日语、西班牙语、法语和韩语翻译。缺少翻译可能导致测试失败。如果不熟悉某种语言，在 PR 中说明即可，我们很乐意协助补全。

编译方法请参阅 [README](README.md#build-from-source)。你贡献的代码将以本项目的 [MIT 许可证](LICENSE)发布。再次感谢你的支持！
