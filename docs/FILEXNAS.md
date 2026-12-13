# FilexNAS

本分支基于 [filex v0.67.0](https://github.com/BRF-Tech/filex/tree/v0.67.0)。以下说明适用于从本分支构建的程序。上游预编译包不包含这些扩展。

## 构建与验证

使用 Node.js 24、pnpm 9.12.0 和 [backend/go.mod](../backend/go.mod) 指定的 Go 工具链，在仓库根目录执行以下命令。使用隔离的测试目录与配置运行嵌入资源检查。

```sh
pnpm install --frozen-lockfile
pnpm run build:all
pnpm run check:embed
```

构建结果位于 `bin/filex`。桌面端复用网页资源，完成上述构建后运行 `pnpm --filter='./desktop' build`。独立应用、语言包和主题需要分别安装或导入。

## 账号、组织与授权

- [Casdoor 组织同步](ORGANIZATION-SYNC.md) 默认关闭。使用单独的目录应用凭据，同步用户、组与直接成员关系。同步与 OIDC 登录分别配置。
- [部门层级](FILEXNAS-GROUP-HIERARCHY.md) 支持下级成员继承祖先目录授权。直接成员关系、管理员身份和系统角色保持独立。
- 分享、权限与收集文件有独立入口。权限页支持按树选择多个组并混选个人，详情侧栏显示授权对象和来源。文件管理器还包含文件夹上传、图片尺寸切换与预览改进。
- [企业微信入口](../web/src/views/WecomExplore.vue) 位于 `/wecom/`。使用两个固定回调地址时，在[登录选项映射](../web/src/lib/filexnasWecom.ts)中替换示例实例 ID、协议、域名和端口，再构建网页和宿主。映射按浏览器的完整 origin 匹配，查询参数不能覆盖匹配结果。私密凭据仅在服务端配置。
- [OIDC](SSO.md) 默认请求 `openid profile`。需要邮箱时显式追加 `email`。新建无邮箱账号需开启 `allow_no_email`，默认关闭。

## 可选组件

| 组件 | 使用方式 |
| --- | --- |
| [简体中文 0.2.11](../language-packs/zh/README.md) | 在应用管理中上传语言包清单，之后在账号设置中选择中文。 |
| [赤陶主题](../themes/terracotta/README.md) | 从后台外观页导入日间和夜间配色。 |
| [团队动态](../backend/filexnas-apps/team-activity/README.md) | 构建 WASM 和 UI，配合本分支的宿主接口安装。 |
| [PDF 阅读器](../filexnas-apps/pdf-reader/README.md) | 在应用目录独立安装依赖，构建并上传 UI 包和清单。 |
| [微盘只读插件](WEDRIVE-PLUGIN.md) | 按服务端架构构建插件，独立配置微盘空间和访问权限。 |

## 已有数据库

升级前备份数据库和配置，先在隔离副本测试迁移。上游使用 `goose_db_version`，本分支的[扩展迁移](../backend/db/migrations/filexnas/)单独使用 `filexnas_db_version`。本版本的迁移终点分别是 146 和 49。旧版扩展迁移 42–46 由升级逻辑处理，避免手工合并两份版本记录。一个旧账号有多个身份绑定时，需先确认迁移方案。
