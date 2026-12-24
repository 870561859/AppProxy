# 参与 AppProxy

欢迎提供使用反馈、改进文档、报告问题或提交代码。小改动可以直接提交 Pull Request；较大的行为变更请先开 Issue 说明场景和方案。

## 报告问题

请提供 AppProxy 版本、Windows 版本、目标应用、上游代理类型、规则类型、复现步骤、预期结果与实际错误。必要时附截图和相关日志片段，隐去密码、令牌及不需要公开的地址。

GitHub 提供 [问题模板](https://github.com/870561859/AppProxy/issues/new/choose)，也可使用 [Gitee Issues](https://gitee.com/mrxieen/app-proxy/issues)。提交前请先搜索相似问题。

## 本地验证

使用 Windows 和 Go 1.24 或更高版本：

```powershell
go test ./...
go vet -unsafeptr=false ./...
go build ./cmd/appproxy
go build ./cmd/appproxyctl
```

提交 Go 代码前运行 `gofmt`。按变更范围验证行为，重点覆盖问题复现，不需要为纯文案或样式调整编写重复测试。UI 变更请附实际截图，说明测试过的窗口尺寸和缩放比例。

驱动集成测试需要管理员权限与明确开启的测试环境，详见 [构建与测试](docs/BUILD_AND_TEST.md)。托管 CI 不启动驱动，也不操作开发者的系统代理或上游 TUN。

## Pull Request

说明要解决的问题、最终行为和验证结果。尽量保持单个 PR 聚焦一个目标，并同步更新相关帮助。提交前确认没有带入个人配置、访问凭据、临时文件或构建产物。

仓库的 Windows CI 检查单元测试、vet 与 GUI/CLI 构建。托管镜像可能缺少中文字体，因此 CI 跳过依赖本机微软雅黑安装的字体探测；字体和界面显示应在本地验证。

项目代码及自有视觉资产采用 [MIT 许可证](LICENSE)。新增第三方内容时请保留来源与许可证，并更新 [第三方说明](THIRD_PARTY_NOTICES.md)。
